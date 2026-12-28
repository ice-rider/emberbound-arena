package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const campaignPath = "/api/v1/campaign"
const campaignBattles = campaignPath + "/battles"

type CampaignService interface {
	Map(context.Context, string) (campaign.MapView, error)
	Battle(context.Context, string, string, campaign.Selection) (json.RawMessage, error)
}

func CampaignRoutes(s CampaignService) func(*http.ServeMux) {
	slots := make(chan struct{}, 4)
	return func(mux *http.ServeMux) {
		for route, method := range map[string]string{campaignPath: "GET", campaignBattles: "POST"} {
			mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private, no-store")
				w.Header().Set("Vary", "Cookie")
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Content-Type-Options", "nosniff")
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
				token := cookies[0].Value
				ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
				defer cancel()
				var valid bool
				ctx, valid = expectedProfile(ctx, r, method == "POST")
				if !valid {
					fail(w, 400, "invalid_request")
					return
				}
				if method == "GET" {
					b, err := io.ReadAll(io.LimitReader(r.Body, 1))
					if err != nil || len(b) != 0 {
						fail(w, 400, "invalid_request")
						return
					}
					m, err := s.Map(ctx, token)
					if err != nil {
						campaignFail(w, err)
						return
					}
					_ = json.NewEncoder(w).Encode(m)
					return
				}
				if !sameSiteWrite(r) {
					fail(w, 403, "cross_site_request")
					return
				}
				mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || mt != "application/json" {
					fail(w, 415, "unsupported_media_type")
					return
				}
				keys := r.Header.Values("Idempotency-Key")
				if len(keys) != 1 || !ledger.ValidLabel(keys[0], 128) {
					fail(w, 400, "invalid_idempotency_key")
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
				q, err := decodePicks(raw, "nodeId")
				if err != nil {
					fail(w, 400, "invalid_request")
					return
				}
				select {
				case slots <- struct{}{}:
					defer func() { <-slots }()
				default:
					w.Header().Set("Retry-After", "1")
					fail(w, 503, "simulation_busy")
					return
				}
				b, err := s.Battle(ctx, token, keys[0], campaign.Selection{NodeID: q.EncounterID, Formation: q.Formation})
				if err != nil {
					campaignFail(w, err)
					return
				}
				_, _ = w.Write(b)
			})
		}
	}
}
func campaignFail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, guest.ErrUnauthenticated):
		fail(w, 401, "unauthenticated")
	case errors.Is(err, guest.ErrProfileChanged):
		fail(w, 409, "profile_changed")
	case errors.Is(err, campaign.ErrNode):
		fail(w, 404, "unknown_node")
	case errors.Is(err, campaign.ErrLocked):
		fail(w, 409, "node_locked")
	case errors.Is(err, ledger.ErrConflict):
		fail(w, 409, "idempotency_conflict")
	case errors.Is(err, trial.ErrFormation):
		fail(w, 422, "invalid_formation")
	case errors.Is(err, trial.ErrHero):
		fail(w, 422, "unavailable_hero")
	default:
		fail(w, 503, "campaign_unavailable")
	}
}
