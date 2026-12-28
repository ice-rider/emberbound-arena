package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/idle"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
)

const IdlePreviewPath = "/api/v1/profile/idle"
const IdleClaimPath = "/api/v1/profile/idle/claim"

type IdleService interface {
	Preview(context.Context, string) (idle.Preview, error)
	Claim(context.Context, string, string) (json.RawMessage, error)
}

// IdleRoutes registers exact routes in the application's existing HTTP mux.
func IdleRoutes(s IdleService) func(*http.ServeMux) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		write := r.URL.Path == IdleClaimPath
		method := http.MethodGet
		if write {
			method = http.MethodPost
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			fail(w, 405, "method_not_allowed")
			return
		}
		if write && !sameSiteWrite(r) {
			fail(w, 403, "cross_site_request")
			return
		}
		// No client timestamp, profile ID, accrual amount or rate is accepted.
		b, e := io.ReadAll(io.LimitReader(r.Body, 1))
		if r.URL.RawQuery != "" || r.URL.ForceQuery || e != nil || len(b) != 0 {
			fail(w, 400, "invalid_request")
			return
		}
		cookies := r.CookiesNamed(cookieName)
		if len(cookies) != 1 || cookies[0].Value == "" {
			fail(w, 401, "unauthenticated")
			return
		}
		token := cookies[0].Value
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		var valid bool
		ctx, valid = expectedProfile(ctx, r, write)
		if !valid {
			fail(w, 400, "invalid_request")
			return
		}
		var body any
		if write {
			keys := r.Header.Values("Idempotency-Key")
			if len(keys) != 1 || !ledger.ValidLabel(keys[0], 128) {
				fail(w, 400, "invalid_idempotency_key")
				return
			}
			body, e = s.Claim(ctx, token, keys[0])
		} else {
			body, e = s.Preview(ctx, token)
		}
		switch {
		case errors.Is(e, guest.ErrUnauthenticated):
			fail(w, 401, "unauthenticated")
		case errors.Is(e, guest.ErrProfileChanged):
			fail(w, 409, "profile_changed")
		case errors.Is(e, ledger.ErrConflict):
			fail(w, 409, "idempotency_conflict")
		case errors.Is(e, ledger.ErrInvalid):
			fail(w, 400, "invalid_request")
		case e != nil:
			fail(w, 503, "idle_unavailable")
		default:
			_ = json.NewEncoder(w).Encode(body)
		}
	})
	return func(mux *http.ServeMux) { mux.Handle(IdlePreviewPath, h); mux.Handle(IdleClaimPath, h) }
}
