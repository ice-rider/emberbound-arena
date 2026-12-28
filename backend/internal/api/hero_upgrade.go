package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/heroupgrade"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"io"
	"net/http"
	"strings"
	"time"
)

const HeroUpgradePath = "/api/v1/profile/heroes/{heroId}/upgrade"

type HeroGrowth interface {
	Preview(context.Context, string, string) (heroupgrade.Preview, error)
	Upgrade(context.Context, string, string, string, string) (json.RawMessage, error)
}

func HeroUpgrade(s HeroGrowth) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			fail(w, 405, "method_not_allowed")
			return
		}
		if r.Method == http.MethodPost && !sameSiteWrite(r) {
			fail(w, 403, "cross_site_request")
			return
		}
		b, e := io.ReadAll(io.LimitReader(r.Body, 1))
		if r.URL.RawQuery != "" || r.URL.ForceQuery || e != nil || len(b) != 0 {
			fail(w, 400, "invalid_request")
			return
		}
		c := r.CookiesNamed(cookieName)
		if len(c) != 1 || c[0].Value == "" {
			fail(w, 401, "unauthenticated")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		var valid bool
		ctx, valid = expectedProfile(ctx, r, r.Method == http.MethodPost)
		if !valid {
			fail(w, 400, "invalid_request")
			return
		}
		hero := r.PathValue("heroId")
		if !ledger.ValidLabel(hero, 64) {
			fail(w, 400, "invalid_request")
			return
		}
		var result any
		if r.Method == http.MethodGet {
			result, e = s.Preview(ctx, c[0].Value, hero)
		} else {
			keys, quotes := r.Header.Values("Idempotency-Key"), r.Header.Values("X-Upgrade-Quote")
			if len(keys) != 1 || !ledger.ValidLabel(keys[0], 128) || len(quotes) != 1 || len(quotes[0]) != 64 {
				fail(w, 400, "invalid_request")
				return
			}
			if _, err := hex.DecodeString(quotes[0]); err != nil || strings.ToLower(quotes[0]) != quotes[0] {
				fail(w, 400, "invalid_request")
				return
			}
			result, e = s.Upgrade(ctx, c[0].Value, hero, keys[0], quotes[0])
		}
		switch {
		case e == nil:
			_ = json.NewEncoder(w).Encode(result)
		case errors.Is(e, guest.ErrUnauthenticated):
			fail(w, 401, "unauthenticated")
		case errors.Is(e, guest.ErrProfileChanged):
			fail(w, 409, "profile_changed")
		case errors.Is(e, heroupgrade.ErrNotOwned):
			fail(w, 404, "hero_not_owned")
		case errors.Is(e, heroupgrade.ErrStale):
			fail(w, 412, "stale_quote")
		case errors.Is(e, heroupgrade.ErrCap):
			fail(w, 409, "level_cap")
		case errors.Is(e, ledger.ErrInsufficient):
			fail(w, 409, "insufficient_coins")
		case errors.Is(e, ledger.ErrConflict):
			fail(w, 409, "idempotency_conflict")
		default:
			fail(w, 503, "upgrade_unavailable")
		}
	})
}

// HeroUpgradeRoutes registers only the authenticated upgrade resource.
func HeroUpgradeRoutes(s HeroGrowth) func(*http.ServeMux) {
	return func(m *http.ServeMux) { m.Handle(HeroUpgradePath, HeroUpgrade(s)) }
}
