package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func readCatalog(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.Open("../../../content/" + name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}
func waveCatalog(t *testing.T) (trialcatalog.Catalog, trialcatalog.Catalog, trialcatalog.Catalog) {
	t.Helper()
	original, err := trialcatalog.Load(readCatalog(t, "catalog/v1/roster.json"))
	if err != nil {
		t.Fatal(err)
	}
	owned, _, err := original.WithRecruits(readCatalog(t, "acquisition/v1/pool.json"))
	if err != nil {
		t.Fatal(err)
	}
	wave, err := owned.WithWave2(readCatalog(t, "catalog/wave2/v1/extension.json"))
	if err != nil {
		t.Fatal(err)
	}
	return original, owned, wave
}
func teams(ids ...string) []trial.Pick {
	var team []trial.Pick
	for i, id := range ids {
		team = append(team, trial.Pick{Slot: i + 1, HeroID: id})
	}
	return team
}
func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	// The anonymous route is not conditional on an identity or account.
	req.Header.Set("Cookie", "__Host-ember_guest=not-an-account")
	req.Header.Set("X-Expected-Profile", "not-an-account")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w
}
func TestWave2NativeContractIsolated(t *testing.T) {
	base, owned, wave := waveCatalog(t)
	originalIDs := []string{"orra", "iven", "vey", "tovrin", "saeli", "brannoc", "neme", "kirsa", "elun", "drost"}
	recruits := []string{"avren", "liora", "veskar"}
	newIDs := []string{"vorren", "mavira", "terrik", "ossin", "lumea", "radek", "tesra"}
	for _, id := range originalIDs {
		a, _ := base.Hero(id)
		b, _ := owned.Hero(id)
		c, _ := wave.Hero(id)
		if a != b || b != c || wave.IsRecruit(id) || wave.IsWave2(id) {
			t.Fatal("starter changed", id)
		}
	}
	for _, id := range recruits {
		b, _ := owned.Hero(id)
		c, _ := wave.Hero(id)
		if base.HasHero(id) || b != c || !wave.IsRecruit(id) || wave.IsWave2(id) {
			t.Fatal("recruit changed", id)
		}
	}
	for _, id := range newIDs {
		if base.HasHero(id) || owned.HasHero(id) || !wave.IsWave2(id) || wave.IsRecruit(id) {
			t.Fatal("wave2 leaked", id)
		}
	}
	if _, err := base.WithWave2(readCatalog(t, "catalog/wave2/v1/extension.json")); err == nil {
		t.Fatal("accepted wrong baseline")
	}
	if _, err := owned.WithWave2(strings.NewReader("{}")); err == nil {
		t.Fatal("accepted different content")
	}
	if _, err := wave.WithWave2(readCatalog(t, "catalog/wave2/v1/extension.json")); err == nil {
		t.Fatal("accepted duplicate extension")
	}
	q := trial.MatchSelection{Attackers: teams(newIDs[:5]...), Defenders: teams("radek", "tesra", "avren", "liora", "veskar")}
	raw, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	svc := trial.MatchService[battle.ResultV2]{Catalog: wave, Entropy: bytes.NewReader(make([]byte, 24)), Engine: trialengine.Wave2Engine{Catalog: wave}}
	mux := http.NewServeMux()
	api.Wave2Routes[battle.ResultV2](svc, 1)(mux)
	w := post(mux, api.Wave2Path, string(raw))
	if w.Code != 200 {
		t.Fatalf("HTTP %d %s", w.Code, w.Body)
	}
	var replay battle.ResultV2
	if err = json.Unmarshal(w.Body.Bytes(), &replay); err != nil {
		t.Fatal(err)
	}
	if replay.CatalogVersion != trialcatalog.ExtendedWave2Version || replay.RulesVersion != battle.RulesVersionV2 || len(replay.InitialFighters) != 10 || len(replay.Events) == 0 || replay.EndTick == 0 {
		t.Fatal("not real wave2 combat")
	}
	for _, f := range replay.InitialFighters {
		hero, ok := wave.Hero(f.HeroID)
		if !ok || f.HP != hero.BaseStats.HP || f.MaxHP != hero.BaseStats.HP || f.MaxEnergy != 100 {
			t.Fatal("not base L1", f)
		}
	}
	for _, word := range []string{"\"seed\"", "\"loadout\"", "\"reward\"", "\"rank\"", "\"profileId\""} {
		if strings.Contains(w.Body.String(), word) {
			t.Fatal("private/reward data leaked", word)
		}
	}
	// A starter-only exhibition still names the full isolated catalog.
	starters := trial.MatchSelection{Attackers: teams(originalIDs[:5]...), Defenders: teams(originalIDs[5:]...)}
	svc.Entropy = bytes.NewReader(make([]byte, 24))
	projected, err := svc.Start(t.Context(), starters)
	if err != nil || projected.CatalogVersion != trialcatalog.ExtendedWave2Version {
		t.Fatalf("starter-only wave version %s %v", projected.CatalogVersion, err)
	}
	// Fail closed even if an expanded catalog is accidentally passed to the live engine.
	isolated := trialengine.Engine{Catalog: wave}
	if _, err = isolated.Simulate(t.Context(), trial.Input{}); err == nil {
		t.Fatal("normal engine used isolated catalog")
	}
	legacy := trial.Service[battle.ResultV2]{Catalog: base, Entropy: bytes.NewReader(make([]byte, 24)), Engine: trialengine.Engine{Catalog: base}}
	w = post(api.Simulation[battle.ResultV2](legacy, 1), api.Path, `{"encounterId":"sluice-echo","formation":[{"slot":1,"heroId":"vorren"},{"slot":2,"heroId":"vey"},{"slot":3,"heroId":"iven"},{"slot":4,"heroId":"saeli"},{"slot":5,"heroId":"kirsa"}]}`)
	if w.Code != 422 {
		t.Fatal("legacy endpoint accepts new hero", w.Code)
	}
}
func TestWave2MalformedAndIllegalTeams(t *testing.T) {
	_, _, wave := waveCatalog(t)
	valid := `{"attackers":[{"slot":1,"heroId":"orra"},{"slot":2,"heroId":"iven"},{"slot":3,"heroId":"vey"},{"slot":4,"heroId":"tovrin"},{"slot":5,"heroId":"vorren"}],"defenders":[{"slot":1,"heroId":"orra"},{"slot":2,"heroId":"iven"},{"slot":3,"heroId":"vey"},{"slot":4,"heroId":"tovrin"},{"slot":5,"heroId":"tesra"}]}`
	for _, tc := range []struct {
		name, path, body string
		code             int
	}{
		{"seed", api.Wave2Path, strings.Replace(valid, `"attackers":`, `"seed":"evil","attackers":`, 1), 400},
		{"extra stat", api.Wave2Path, strings.Replace(valid, `"slot":1`, `"hp":999,"slot":1`, 1), 400},
		{"null", api.Wave2Path, strings.Replace(valid, `"slot":1`, `"slot":null`, 1), 400},
		{"duplicate field", api.Wave2Path, strings.Replace(valid, `"slot":1`, `"slot":1,"slot":1`, 1), 400},
		{"trailing", api.Wave2Path, valid + "{}", 400}, {"query", api.Wave2Path + "?profileId=mine", valid, 400}, {"too big", api.Wave2Path, strings.Repeat(" ", 4097), 413},
		{"duplicate hero", api.Wave2Path, strings.Replace(valid, "vorren", "orra", 1), 422},
		{"duplicate slot", api.Wave2Path, strings.Replace(valid, `"slot":5`, `"slot":1`, 1), 422},
		{"out of range", api.Wave2Path, strings.Replace(valid, `"slot":5`, `"slot":6`, 1), 422},
		{"unknown", api.Wave2Path, strings.Replace(valid, "tesra", "missing", 1), 422},
		{"wrong count", api.Wave2Path, `{"attackers":[],"defenders":[]}`, 422}, {"mirror", api.Wave2Path, valid, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := trial.MatchService[battle.ResultV2]{Catalog: wave, Entropy: bytes.NewReader(make([]byte, 24)), Engine: trialengine.Wave2Engine{Catalog: wave}}
			mux := http.NewServeMux()
			api.Wave2Routes[battle.ResultV2](svc, 1)(mux)
			w := post(mux, tc.path, tc.body)
			if w.Code != tc.code {
				t.Fatalf("got %d %s want %d", w.Code, w.Body, tc.code)
			}
		})
	}
}
