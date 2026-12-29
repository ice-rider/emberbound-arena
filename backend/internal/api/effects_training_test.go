package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

type denySimulation struct{ t *testing.T }

func (s denySimulation) Simulate(context.Context, trial.Input) (struct{}, error) {
	s.t.Helper()
	s.t.Fatal("invalid intent reached simulation")
	return struct{}{}, errors.New("unreachable")
}

type denyEntropy struct{ t *testing.T }

func (s denyEntropy) Read([]byte) (int, error) {
	s.t.Helper()
	s.t.Fatal("invalid intent consumed entropy")
	return 0, io.EOF
}

// These are input-only tests against the actual codec, route and service. No
// placeholder engine return is treated as a successful training replay.
func TestEffectsIntentRejectedBeforeEntropy(t *testing.T) {
	base, _, _ := waveCatalog(t)
	a := teams("orra", "iven", "vey", "neme", "saeli")
	d := teams("kirsa", "elun", "brannoc", "drost", "tovrin")
	raw, err := json.Marshal(trial.MatchSelection{Attackers: a, Defenders: d})
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	type fixture struct {
		name, method, path, media, body string
		status                          int
	}
	cases := []fixture{
		{"seed", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "{", "{\"seed\":\"0000000000000042\",", 1), 400},
		{"stats", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"heroId\":\"orra\"", "\"heroId\":\"orra\",\"attack\":999999", 1), 400},
		{"gear", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "{", "{\"gear\":[],", 1), 400},
		{"effects", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "{", "{\"effects\":[],", 1), 400},
		{"mode", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "{", "{\"auto\":false,", 1), 400},
		{"version", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "{", "{\"rulesVersion\":\"classic-skills-v2\",", 1), 400},
		{"duplicate key", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"slot\":1", "\"slot\":1,\"slot\":2", 1), 400},
		{"case alias", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"slot\":1", "\"Slot\":1", 1), 400},
		{"null ID", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"orra\"", "null", 1), 400},
		{"unknown hero", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"orra\"", "\"unknown\"", 1), 422},
		{"outside first slice", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"orra\"", "\"vorren\"", 1), 422},
		{"duplicate subject", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"orra\"", "\"iven\"", 1), 422},
		{"duplicate slot", "POST", api.EffectsTrainingPath, "application/json", strings.Replace(body, "\"slot\":1", "\"slot\":2", 1), 422},
		{"extra query", "POST", api.EffectsTrainingPath + "?seed=1", "application/json", body, 400},
		{"empty query", "POST", api.EffectsTrainingPath + "?", "application/json", body, 400},
		{"wrong method", "GET", api.EffectsTrainingPath, "application/json", body, 405},
		{"wrong media", "POST", api.EffectsTrainingPath, "text/plain", body, 415},
		{"oversize", "POST", api.EffectsTrainingPath, "application/json", strings.Repeat("x", 4097), 413},
		{"wrong route", "POST", "/api/v4/battles/effects/simulate", "application/json", body, 404},
	}
	svc := trial.EffectsTrainingService[struct{}]{Catalog: base, Entropy: denyEntropy{t}, Engine: denySimulation{t}}
	mux := http.NewServeMux()
	api.EffectsTrainingRoutes[struct{}](svc, 1)(mux)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
			req.Header.Set("Content-Type", c.media)
			req.Header.Set("Cookie", "__Host-ember_guest=not-authorized")
			req.Header.Set("X-Expected-Profile", "not-authorized")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != c.status {
				t.Fatalf("HTTP %d != %d: %s", w.Code, c.status, w.Body)
			}
			if w.Code != 404 && (w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff") {
				t.Fatal("missing response boundary")
			}
			if w.Header().Get("Set-Cookie") != "" {
				t.Fatal("unexpected account state")
			}
		})
	}
}

type scopedProbe struct {
	want    trial.Input
	checked bool
	t       *testing.T
}

var errStoppedProbe = errors.New("stop before simulation")

func (s *scopedProbe) Simulate(_ context.Context, i trial.Input) (struct{}, error) {
	if i != s.want {
		s.t.Fatalf("noncanonical or unset trusted input: %+v", i)
	}
	s.checked = true
	return struct{}{}, errStoppedProbe
}
func TestEffectsServiceTrustedInputOnly(t *testing.T) {
	roster, _, _ := waveCatalog(t)
	atk := teams("orra", "iven", "vey", "neme", "saeli")
	def := teams("kirsa", "elun", "brannoc", "drost", "tovrin")
	want := trial.Input{BattleID: "b-000102030405060708090a0b0c0d0e0f", Seed: "1011121314151617", EncounterID: trial.EffectsEncounter, Attackers: [5]trial.Pick(atk), Defenders: [5]trial.Pick(def)}
	probe := &scopedProbe{want: want, t: t}
	entropy := make([]byte, 24)
	for i := range entropy {
		entropy[i] = byte(i)
	}
	svc := trial.EffectsTrainingService[struct{}]{Catalog: roster, Entropy: bytes.NewReader(entropy), Engine: probe}
	// Intent order must not decide cast order; reaching the probe does not
	// represent game completion and must return the deliberate test error.
	atk[0], atk[4] = atk[4], atk[0]
	def[1], def[3] = def[3], def[1]
	if _, err := svc.Start(t.Context(), trial.MatchSelection{Attackers: atk, Defenders: def}); !errors.Is(err, errStoppedProbe) || !probe.checked {
		t.Fatal("trusted input boundary failed", err)
	}
}
