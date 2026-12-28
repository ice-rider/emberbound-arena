package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
)

const cookieName = "__Host-ember_guest"
const guestPath = "/api/v1/session/guest"
const profilePath = "/api/v1/profile"
const walletPath = "/api/v1/profile/wallet"
const inventoryPath = "/api/v1/profile/inventory"

type WalletReader interface {
	Coins(context.Context, string) (int64, error)
}

// GuestRoutes guards the whole private profile API. There is deliberately no
// endpoint that accepts an account ID from a path, query, header or JSON body.
func GuestRoutes(s guest.Service, wallet WalletReader) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Cookie")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		method := http.MethodGet
		if r.URL.Path == guestPath {
			method = http.MethodPost
		}
		if r.Method != method {
			w.Header().Set("Allow", method)
			fail(w, 405, "method_not_allowed")
			return
		}
		if method == http.MethodPost && !sameSiteWrite(r) {
			fail(w, 403, "cross_site_request")
			return
		}
		// Reject all input, including a body using chunked transfer encoding.
		b, readErr := io.ReadAll(io.LimitReader(r.Body, 1))
		if r.URL.RawQuery != "" || r.URL.ForceQuery || readErr != nil || len(b) != 0 {
			fail(w, 400, "invalid_request")
			return
		}
		var token string
		cookies := r.CookiesNamed(cookieName)
		if len(cookies) > 1 || (len(cookies) == 1 && cookies[0].Value == "") {
			fail(w, 401, "unauthenticated")
			return
		}
		if len(cookies) == 1 {
			token = cookies[0].Value
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if r.URL.Path != guestPath {
			var valid bool
			ctx, valid = expectedProfile(ctx, r, false)
			if !valid {
				fail(w, 400, "invalid_request")
				return
			}
		}
		var body any
		var err error
		status := http.StatusOK
		switch r.URL.Path {
		case guestPath:
			var issued string
			body, issued, err = s.Enter(ctx, token)
			if err == nil && issued != "" {
				http.SetCookie(w, &http.Cookie{Name: cookieName, Value: issued, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(guest.Lifetime / time.Second)})
				status = http.StatusCreated
			}
		case profilePath:
			body, err = s.Authenticate(ctx, token)
		case walletPath:
			var coins int64
			coins, err = wallet.Coins(ctx, token)
			body = struct {
				Coins string `json:"coins"`
			}{strconv.FormatInt(coins, 10)}
		case inventoryPath:
			var items []guest.Item
			items, err = s.Inventory(ctx, token)
			body = struct {
				Items []guest.Item `json:"items"`
			}{items}
		default:
			http.NotFound(w, r)
			return
		}
		if errors.Is(err, guest.ErrUnauthenticated) {
			fail(w, 401, "unauthenticated")
			return
		}
		if errors.Is(err, guest.ErrProfileChanged) {
			fail(w, 409, "profile_changed")
			return
		}
		if err != nil {
			fail(w, 503, "profile_unavailable")
			return
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	})
}
func sameSiteWrite(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "none" && site != "same-origin" {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		return err == nil && (u.Scheme == "https" || (u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) && strings.EqualFold(u.Host, r.Host)
	}
	return true
}
