package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

type observe struct {
	calls int
	err   error
}

func (s *observe) Start(_ context.Context, _ trial.Selection) (string, error) {
	s.calls++
	return "adapter-test", s.err
}

func TestRejectsUntrustedFieldsAndOversizedBody(t *testing.T) {
	const b = `{"encounterId":"sluice-echo","formation":[]}`
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"seed", strings.Replace(b, "}", `,"seed":"1"}`, 1), 400},
		{"outcome", strings.Replace(b, "}", `,"outcome":"attacker"}`, 1), 400},
		{"stats", strings.Replace(b, "[]", `[{"slot":1,"heroId":"orra","hp":999}]`, 1), 400},
		{"duplicate", strings.Replace(b, "}", `,"formation":[]}`, 1), 400},
		{"trailing", b + b, 400}, {"case", strings.Replace(b, "formation", "Formation", 1), 400},
		{"null typed slot", strings.Replace(b, "[]", `[{"slot":null,"heroId":"orra"}]`, 1), 400},
		{"too large", strings.Repeat(" ", 4097), 413},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &observe{}
			req := httptest.NewRequest(http.MethodPost, Path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			Simulation[string](s, 1).ServeHTTP(w, req)
			if w.Code != tc.status || s.calls != 0 {
				t.Fatalf("HTTP %d, starts %d", w.Code, s.calls)
			}
		})
	}
}
func TestErrorsAreStableAndNonCacheable(t *testing.T) {
	s := &observe{err: trial.ErrHero}
	req := httptest.NewRequest(http.MethodPost, Path, strings.NewReader(`{"encounterId":"sluice-echo","formation":[{"slot":1,"heroId":"absent"}]}`))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	w := httptest.NewRecorder()
	Simulation[string](s, 1).ServeHTTP(w, req)
	var body struct{ Error struct{ Code string } }
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if w.Code != 422 || body.Error.Code != "unknown_hero" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Result().Status, body)
	}
}

type holdingStarter struct{ entered, release chan struct{} }

func (s holdingStarter) Start(ctx context.Context, _ trial.Selection) (string, error) {
	close(s.entered)
	select {
	case <-s.release:
		return "test", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
func TestCapacityRejectsExcessSimulationWithoutStartingIt(t *testing.T) {
	start := holdingStarter{make(chan struct{}), make(chan struct{})}
	h := Simulation[string](start, 1)
	attempt := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, Path, strings.NewReader(`{"encounterId":"sluice-echo","formation":[]}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	finished := make(chan *httptest.ResponseRecorder, 1)
	go func() { finished <- attempt() }()
	<-start.entered
	denied := attempt()
	close(start.release)
	ok := <-finished
	if ok.Code != 200 || denied.Code != 503 || denied.Header().Get("Retry-After") != "1" || !strings.Contains(denied.Body.String(), "simulation_busy") {
		t.Fatalf("first %d; concurrent %d %s", ok.Code, denied.Code, denied.Body.String())
	}
}
