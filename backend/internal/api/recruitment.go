package api

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/recruitment"
)

const RecruitmentPath = "/api/v1/profile/recruitment"

type Recruiter interface {
	Preview(context.Context, string) (recruitment.Offer, error)
	Recruit(context.Context, string, string, string, recruitment.Intent) (json.RawMessage, error)
}

func RecruitmentRoutes(s Recruiter) func(*http.ServeMux) {
	return func(m *http.ServeMux) {
		m.HandleFunc(RecruitmentPath, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "private, no-store")
			w.Header().Set("Vary", "Cookie")
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			post := r.Method == "POST"
			if !post && r.Method != "GET" {
				w.Header().Set("Allow", "GET, POST")
				fail(w, 405, "method_not_allowed")
				return
			}
			if r.URL.RawQuery != "" || r.URL.ForceQuery {
				fail(w, 400, "invalid_request")
				return
			}
			if post && !sameSiteWrite(r) {
				fail(w, 403, "cross_site_request")
				return
			}
			cookies := r.CookiesNamed(cookieName)
			if len(cookies) != 1 || cookies[0].Value == "" {
				fail(w, 401, "unauthenticated")
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			ctx, ok := expectedProfile(ctx, r, post)
			if !ok {
				fail(w, 400, "invalid_request")
				return
			}
			body, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
			if e != nil {
				var large *http.MaxBytesError
				if errors.As(e, &large) {
					fail(w, 413, "request_too_large")
				} else {
					fail(w, 400, "invalid_request")
				}
				return
			}
			token := cookies[0].Value
			if !post {
				if len(body) != 0 {
					fail(w, 400, "invalid_request")
					return
				}
				offer, e := s.Preview(ctx, token)
				if e != nil {
					recruitFail(w, e)
					return
				}
				_ = json.NewEncoder(w).Encode(offer)
				return
			}
			mt, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if e != nil || mt != "application/json" {
				fail(w, 415, "unsupported_media_type")
				return
			}
			keys, qs := r.Header.Values("Idempotency-Key"), r.Header.Values("X-Recruitment-Quote")
			if len(keys) != 1 || !ledger.ValidLabel(keys[0], 128) {
				fail(w, 400, "invalid_idempotency_key")
				return
			}
			if len(qs) != 1 || len(qs[0]) != 64 || strings.ToLower(qs[0]) != qs[0] {
				fail(w, 400, "invalid_request")
				return
			}
			if _, e = hex.DecodeString(qs[0]); e != nil {
				fail(w, 400, "invalid_request")
				return
			}
			i, ok := decodeRecruitment(body)
			if !ok {
				fail(w, 400, "invalid_request")
				return
			}
			raw, e := s.Recruit(ctx, token, keys[0], qs[0], i)
			if e != nil {
				recruitFail(w, e)
				return
			}
			_, _ = w.Write(raw)
		})
	}
}
func decodeRecruitment(b []byte) (recruitment.Intent, bool) {
	for _, choice := range []bool{false, true} {
		var i recruitment.Intent
		d := json.NewDecoder(bytes.NewReader(b))
		fields := map[string]func() error{"poolVersion": scalar(d, &i.PoolVersion), "mode": scalar(d, &i.Mode)}
		if choice {
			fields["heroId"] = scalar(d, &i.HeroID)
		}
		if object(d, fields) != nil {
			continue
		}
		if _, e := d.Token(); e != io.EOF {
			continue
		}
		return i, ledger.ValidLabel(i.PoolVersion, 64) && ((!choice && i.Mode == "draw") || (choice && i.Mode == "choose" && ledger.ValidLabel(i.HeroID, 64)))
	}
	return recruitment.Intent{}, false
}
func recruitFail(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, guest.ErrUnauthenticated):
		fail(w, 401, "unauthenticated")
	case errors.Is(e, guest.ErrProfileChanged):
		fail(w, 409, "profile_changed")
	case errors.Is(e, ledger.ErrConflict):
		fail(w, 409, "idempotency_conflict")
	case errors.Is(e, recruitment.ErrPool):
		fail(w, 409, "pool_changed")
	case errors.Is(e, recruitment.ErrQuote):
		fail(w, 412, "stale_quote")
	case errors.Is(e, recruitment.ErrTickets):
		fail(w, 409, "insufficient_earned")
	case errors.Is(e, recruitment.ErrChoice):
		fail(w, 409, "choice_required")
	case errors.Is(e, recruitment.ErrTarget):
		fail(w, 409, "not_selectable")
	case errors.Is(e, recruitment.ErrIntent):
		fail(w, 400, "invalid_request")
	default:
		fail(w, 503, "recruitment_unavailable")
	}
}
