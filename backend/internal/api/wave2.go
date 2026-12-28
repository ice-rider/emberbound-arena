package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const Wave2Path = "/api/v1/battles/wave2/simulate"

type MatchStarter[R any] interface {
	Start(context.Context, trial.MatchSelection) (R, error)
}

// Wave2Routes uses the bounded stateless simulation pipeline, never the guest
// campaign/practice ledger, authentication or account read path.
func Wave2Routes[R any](svc MatchStarter[R], capacity int) func(*http.ServeMux) {
	h := simulation(svc.Start, decodeWave2, capacity)
	return func(m *http.ServeMux) {
		m.Handle(Wave2Path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.RawQuery != "" || r.URL.ForceQuery {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				fail(w, 400, "invalid_request")
				return
			}
			h.ServeHTTP(w, r)
		}))
	}
}
func decodeWave2(raw []byte) (trial.MatchSelection, error) {
	var q trial.MatchSelection
	if len(raw) > maxRequestBytes {
		return q, errJSON
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	readTeam := func(dst *[]trial.Pick) func() error {
		return func() error {
			if !delim(d, '[') {
				return errJSON
			}
			for d.More() {
				var p trial.Pick
				if err := object(d, map[string]func() error{"slot": scalar(d, &p.Slot), "heroId": scalar(d, &p.HeroID)}); err != nil {
					return err
				}
				*dst = append(*dst, p)
			}
			if !delim(d, ']') {
				return errJSON
			}
			return nil
		}
	}
	if err := object(d, map[string]func() error{"attackers": readTeam(&q.Attackers), "defenders": readTeam(&q.Defenders)}); err != nil {
		return q, err
	}
	if _, err := d.Token(); err != io.EOF {
		return q, errJSON
	}
	return q, nil
}
