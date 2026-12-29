package api

import "net/http"

const EffectsTrainingPath = "/api/v1/battles/effects/simulate"
const EffectsMaxRequestBytes = maxRequestBytes

// EffectsTrainingRoutes registers the separate v3 transport. Native HTTP and
// the stateless WASM host must use this very same bounded handler and decoder.
// Do not register it before the complete v3 catalogue and world are available.
func EffectsTrainingRoutes[R any](svc MatchStarter[R], capacity int) func(*http.ServeMux) {
	h := simulation(svc.Start, decodeWave2, capacity) // identical intent shape, different rules/use case
	return func(m *http.ServeMux) {
		m.Handle(EffectsTrainingPath, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
