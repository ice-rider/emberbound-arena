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
	"github.com/ice-rider/emberbound-arena/backend/internal/practice"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const PracticePath = "/api/v1/profile/practice"

type Practice interface {
	Read(context.Context, string) (practice.View, error)
	Assign(context.Context, string, string, practice.Change) (json.RawMessage, error)
	Battle(context.Context, string, string, practice.Request) (json.RawMessage, error)
}

func PracticeRoutes(s Practice) func(*http.ServeMux) {
	capacity := make(chan struct{}, 4)
	return func(m *http.ServeMux) {
		for _, action := range []string{"", "/slots", "/battles"} {
			m.HandleFunc(PracticePath+action, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				w.Header().Set("Vary", "Cookie")
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				method := "GET"
				if action != "" {
					method = "POST"
				}
				if r.Method != method {
					w.Header().Set("Allow", method)
					fail(w, 405, "method_not_allowed")
					return
				}
				if r.URL.RawQuery != "" || r.URL.ForceQuery {
					fail(w, 400, "invalid_request")
					return
				}
				cookies := r.CookiesNamed(cookieName)
				if len(cookies) != 1 || cookies[0].Value == "" {
					fail(w, 401, "unauthenticated")
					return
				}
				ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
				defer cancel()
				ctx, ok := expectedProfile(ctx, r, true)
				if !ok {
					fail(w, 400, "invalid_request")
					return
				}
				if method == "POST" && !sameSiteWrite(r) {
					fail(w, 403, "cross_site_request")
					return
				}
				raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
				if err != nil {
					var large *http.MaxBytesError
					if errors.As(err, &large) {
						fail(w, 413, "request_too_large")
					} else {
						fail(w, 400, "invalid_request")
					}
					return
				}
				token := cookies[0].Value
				if method == "GET" {
					if len(raw) != 0 {
						fail(w, 400, "invalid_request")
						return
					}
					v, e := s.Read(ctx, token)
					if e != nil {
						practiceFail(w, e)
						return
					}
					_ = json.NewEncoder(w).Encode(v)
					return
				}
				if mt, _, e := mime.ParseMediaType(r.Header.Get("Content-Type")); e != nil || mt != "application/json" {
					fail(w, 415, "unsupported_media_type")
					return
				}
				keys := r.Header.Values("Idempotency-Key")
				if len(keys) != 1 || !ledger.ValidLabel(keys[0], 128) {
					fail(w, 400, "invalid_idempotency_key")
					return
				}
				qs := r.Header.Values("X-Practice-Quote")
				if len(qs) != 1 || len(qs[0]) != 64 || strings.ToLower(qs[0]) != qs[0] {
					fail(w, 400, "invalid_request")
					return
				}
				if _, e := hex.DecodeString(qs[0]); e != nil {
					fail(w, 400, "invalid_request")
					return
				}
				var out json.RawMessage
				if action == "/slots" {
					change, ok := decodeSlot(raw)
					if !ok {
						fail(w, 400, "invalid_request")
						return
					}
					change.Quote = qs[0]
					out, err = s.Assign(ctx, token, keys[0], change)
				} else {
					pick, e := decodePicks(raw, "encounterId")
					if e != nil {
						fail(w, 400, "invalid_request")
						return
					}
					select {
					case capacity <- struct{}{}:
						defer func() { <-capacity }()
					default:
						w.Header().Set("Retry-After", "1")
						fail(w, 503, "simulation_busy")
						return
					}
					out, err = s.Battle(ctx, token, keys[0], practice.Request{Quote: qs[0], Encounter: pick.EncounterID, Formation: pick.Formation})
				}
				if err != nil {
					practiceFail(w, err)
					return
				}
				_, _ = w.Write(out)
			})
		}
	}
}
func decodeSlot(raw []byte) (practice.Change, bool) {
	var c practice.Change
	var id *string
	d := json.NewDecoder(bytes.NewReader(raw))
	e := object(d, map[string]func() error{"slot": scalar(d, &c.Slot), "heroId": func() error { return d.Decode(&id) }})
	if e != nil {
		return c, false
	}
	if _, e = d.Token(); e != io.EOF {
		return c, false
	}
	if id != nil {
		if !ledger.ValidLabel(*id, 64) {
			return c, false
		}
		c.Hero = *id
	}
	return c, true
}
func practiceFail(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, guest.ErrUnauthenticated):
		fail(w, 401, "unauthenticated")
	case errors.Is(e, guest.ErrProfileChanged):
		fail(w, 409, "profile_changed")
	case errors.Is(e, ledger.ErrConflict):
		fail(w, 409, "idempotency_conflict")
	case errors.Is(e, practice.ErrStale):
		fail(w, 412, "stale_practice")
	case errors.Is(e, practice.ErrSlot):
		fail(w, 422, "invalid_training_slot")
	case errors.Is(e, practice.ErrDuplicate):
		fail(w, 409, "hero_already_training")
	case errors.Is(e, trial.ErrHero):
		fail(w, 422, "unavailable_hero")
	case errors.Is(e, trial.ErrEncounter):
		fail(w, 404, "unknown_encounter")
	case errors.Is(e, trial.ErrFormation):
		fail(w, 422, "invalid_formation")
	default:
		fail(w, 503, "practice_unavailable")
	}
}
