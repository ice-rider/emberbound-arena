package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/idle"
)

type idleSpy struct{ calls int }

func (s *idleSpy) Preview(context.Context, string) (idle.Preview, error) {
	s.calls++
	return idle.Preview{Coins: "30"}, nil
}
func (s *idleSpy) Claim(context.Context, string, string) (json.RawMessage, error) {
	s.calls++
	return json.RawMessage(`{"claimedCoins":"30"}`), nil
}
func TestIdleHTTPTrustBoundary(t *testing.T) {
	for _, c := range []struct {
		name, method, path, body, key, origin, cookie string
		want                                          int
	}{
		{"preview", "GET", IdlePreviewPath, "", "", "", "token", 200},
		{"private", "GET", IdlePreviewPath, "", "", "", "", 401},
		{"client time query", "GET", IdlePreviewPath + "?now=9999999999", "", "", "", "token", 400},
		{"client claim time", "POST", IdleClaimPath, `{"now":9999999999}`, "req", "", "token", 400},
		{"wrong origin", "POST", IdleClaimPath, "", "req", "https://someone.example", "token", 403},
		{"missing key", "POST", IdleClaimPath, "", "", "", "token", 400},
		{"wrong method", "GET", IdleClaimPath, "", "", "", "token", 405},
		{"claim", "POST", IdleClaimPath, "", "req", "", "token", 200},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := new(idleSpy)
			h := http.NewServeMux()
			IdleRoutes(s)(h)
			r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			if c.cookie != "" {
				r.AddCookie(&http.Cookie{Name: cookieName, Value: c.cookie})
			}
			if c.key != "" {
				r.Header.Set("Idempotency-Key", c.key)
				r.Header.Set("X-Expected-Profile", "00000000-0000-0000-0000-000000000001")
			}
			if c.origin != "" {
				r.Header.Set("Origin", c.origin)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.want || (w.Code == 200) != (s.calls == 1) || w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal(w.Code, s.calls, w.Body.String())
			}
		})
	}
}
