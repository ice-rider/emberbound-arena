package api

import (
	"context"
	"net/http"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
)

// expectedProfile preserves a caller's observed account identity across retries.
// Only the cookie authentication service resolves the actual owner.
func expectedProfile(ctx context.Context, r *http.Request, required bool) (context.Context, bool) {
	values := r.Header.Values("X-Expected-Profile")
	if !required && len(values) == 0 {
		return ctx, true
	}
	if len(values) != 1 || !guest.ValidProfileID(values[0]) {
		return ctx, false
	}
	return guest.WithExpectedProfile(ctx, values[0]), true
}
