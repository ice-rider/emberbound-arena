package api

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventory"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
)

const InventoryPath = "/api/v1/profile/equipment"

type Inventory interface {
	Read(context.Context, string) (inventory.View, error)
	Equip(context.Context, string, string, inventory.Change) (json.RawMessage, error)
	Promote(context.Context, string, string, inventory.Promotion) (json.RawMessage, error)
	Choose(context.Context, string, string, inventory.Pick) (json.RawMessage, error)
}

var itemUUID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

func InventoryRoutes(s Inventory) func(*http.ServeMux) {
	return func(m *http.ServeMux) {
		for _, action := range []string{"", "/equip", "/ascend", "/starter-copy"} {
			m.HandleFunc(InventoryPath+action, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				w.Header().Set("Vary", "Cookie")
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				write := action != ""
				method := "GET"
				if write {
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
				cs := r.CookiesNamed(cookieName)
				if len(cs) != 1 || cs[0].Value == "" {
					fail(w, 401, "unauthenticated")
					return
				}
				ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
				defer cancel()
				ctx, ok := expectedProfile(ctx, r, write)
				if !ok {
					fail(w, 400, "invalid_request")
					return
				}
				if !write {
					b, e := io.ReadAll(io.LimitReader(r.Body, 1))
					if len(b) != 0 || e != nil {
						fail(w, 400, "invalid_request")
						return
					}
					v, e := s.Read(ctx, cs[0].Value)
					if e != nil {
						inventoryFail(w, e)
						return
					}
					_ = json.NewEncoder(w).Encode(v)
					return
				}
				if !sameSiteWrite(r) {
					fail(w, 403, "cross_site_request")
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
				d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
				var hero, slot, quote string
				var instance *string
				var rev *int64
				fields := map[string]func() error{"heroId": scalar(d, &hero)}
				switch action {
				case "/equip":
					fields["slot"] = scalar(d, &slot)
					fields["expectedRevision"] = func() error { return d.Decode(&rev) }
					fields["instanceId"] = func() error { return d.Decode(&instance) }
				case "/ascend":
					fields["quote"] = scalar(d, &quote)
				}
				if e := object(d, fields); e != nil {
					fail(w, 400, "invalid_request")
					return
				}
				if _, e := d.Token(); e != io.EOF || !ledger.ValidLabel(hero, 64) {
					fail(w, 400, "invalid_request")
					return
				}
				var b json.RawMessage
				var e error
				switch action {
				case "/equip":
					if rev == nil || *rev < 0 || !ledger.ValidLabel(slot, 16) || (instance != nil && !itemUUID.MatchString(*instance)) {
						fail(w, 400, "invalid_request")
						return
					}
					b, e = s.Equip(ctx, cs[0].Value, keys[0], inventory.Change{Hero: hero, Slot: slot, Revision: *rev, Instance: instance})
				case "/ascend":
					q, er := hex.DecodeString(quote)
					if er != nil || len(q) != 32 || strings.ToLower(quote) != quote {
						fail(w, 400, "invalid_request")
						return
					}
					b, e = s.Promote(ctx, cs[0].Value, keys[0], inventory.Promotion{Hero: hero, Quote: quote})
				case "/starter-copy":
					b, e = s.Choose(ctx, cs[0].Value, keys[0], inventory.Pick{Hero: hero})
				}
				if e != nil {
					inventoryFail(w, e)
					return
				}
				_, _ = w.Write(b)
			})
		}
	}
}
func inventoryFail(w http.ResponseWriter, e error) {
	switch {
	case errors.Is(e, guest.ErrUnauthenticated):
		fail(w, 401, "unauthenticated")
	case errors.Is(e, guest.ErrProfileChanged):
		fail(w, 409, "profile_changed")
	case errors.Is(e, ledger.ErrConflict):
		fail(w, 409, "idempotency_conflict")
	case errors.Is(e, inventory.ErrUnknown):
		fail(w, 404, "resource_not_owned")
	case errors.Is(e, inventory.ErrStale):
		fail(w, 412, "stale_inventory")
	case errors.Is(e, inventory.ErrSlot):
		fail(w, 422, "incompatible_item")
	case errors.Is(e, inventory.ErrEquipped):
		fail(w, 409, "item_in_use")
	case errors.Is(e, inventory.ErrRecipe):
		fail(w, 409, "recipe_unavailable")
	case errors.Is(e, inventory.ErrChoice):
		fail(w, 409, "choice_unavailable")
	default:
		fail(w, 503, "inventory_unavailable")
	}
}
