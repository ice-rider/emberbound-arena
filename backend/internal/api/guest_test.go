package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
)

func TestGuestPrivateBoundary(t *testing.T) {
	// Nil storage is intentional: none of these invalid HTTP inputs may reach it.
	h := GuestRoutes(guest.Service{}, nil)
	for _, tc := range []struct {
		name, method, path, body, cookie, origin string
		want                                     int
	}{
		{"read without cookie", "GET", profilePath, "", "", "", 401},
		{"write not readable", "GET", guestPath, "", "", "", 405},
		{"unknown token format", "POST", guestPath, "", cookieName + "=bad", "", 401},
		{"no duplicate credentials", "POST", guestPath, "", cookieName + "=a; " + cookieName + "=b", "", 401},
		{"no empty credential", "POST", guestPath, "", cookieName + "=", "", 401},
		{"no authority in JSON", "POST", guestPath, `{"id":"other"}`, "", "", 400},
		{"no wallet owner injection", "GET", walletPath + "?profileId=other", "", "", "", 400},
		{"no mint over HTTP", "POST", walletPath, `{"coins":100}`, "", "", 405},
		{"no query on projection", "GET", inventoryPath + "?profileId=other", "", "", "", 400},
		{"cross-origin write", "POST", guestPath, "", "", "https://different.example", 403},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.cookie != "" {
				r.Header.Set("Cookie", tc.cookie)
			}
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") || len(w.Result().Cookies()) != 0 {
				t.Fatalf("status %d, headers %v", w.Code, w.Header())
			}
		})
	}
}
