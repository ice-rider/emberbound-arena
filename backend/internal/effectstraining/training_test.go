package effectstraining

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/replay"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/world"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

func testPaths() Paths {
	const root = "../../../content/"
	return Paths{root + "catalog/v1/roster.json", root + "acquisition/v1/pool.json", root + "catalog/wave2/v1/extension.json", root + "catalog/enhanced/v1/effects.json", root + "catalog/enhanced/v1/kits.json"}
}
func entropy() *bytes.Reader {
	data := make([]byte, 24)
	for i := range 16 {
		data[i] = byte(i)
	}
	data[23] = 0x42
	return bytes.NewReader(data)
}
func picks(names ...string) []trial.Pick {
	out := make([]trial.Pick, len(names))
	for i, id := range names {
		out[i] = trial.Pick{Slot: i + 1, HeroID: id}
	}
	return out
}
func fixtures() []trial.MatchSelection {
	return []trial.MatchSelection{
		{Attackers: picks("iven", "orra", "neme", "vey", "saeli"), Defenders: picks("kirsa", "elun", "brannoc", "drost", "tovrin")},
		{Attackers: picks("vey", "iven", "orra", "neme", "tovrin"), Defenders: picks("elun", "kirsa", "saeli", "brannoc", "drost")},
	}
}
func call(t *testing.T, e *Engine, q trial.MatchSelection) []byte {
	t.Helper()
	raw, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, api.EffectsTrainingPath, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "__Host-ember_guest=not-a-session")
	req.Header.Set("X-Expected-Profile", "not-an-account")
	rec := httptest.NewRecorder()
	e.Handler(entropy(), 1).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("HTTP %d: %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("transport boundary")
	}
	return rec.Body.Bytes()
}

type parsedRow struct {
	Seq  int
	Tick uint32
	Kind string
	Data json.RawMessage
}

func TestCompleteTrainingNativeWASM(t *testing.T) {
	start := time.Now()
	e, err := LoadPaths(testPaths())
	if err != nil {
		t.Fatal(err)
	}
	if e.HasHero("vorren") || !e.HasHero("orra") {
		t.Fatal("wrong allowed first slice")
	}
	for i, q := range fixtures() {
		raw := call(t, e, q)
		slices.Reverse(q.Attackers)
		slices.Reverse(q.Defenders)
		if !bytes.Equal(raw, call(t, e, q)) {
			t.Fatal("wire order changes canonical result")
		}
		var out struct {
			ContractVersion, RulesVersion, CatalogVersion, EffectsVersion, BattleID, Outcome, Reason string
			EndTick                                                                                  uint32
			InitialFighters                                                                          []json.RawMessage
			Events                                                                                   []parsedRow
		}
		if err = json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		if out.ContractVersion != "battle.v3" || out.RulesVersion != "classic-effects-v3" || out.EndTick == 0 || len(out.InitialFighters) != 10 {
			t.Fatal("wrong complete battle metadata")
		}
		kinds := make(map[string]int)
		seen := map[string]bool{}
		opening := false
		for n, row := range out.Events {
			if n != row.Seq {
				t.Fatal("wrong seq")
			}
			kinds[row.Kind]++
			switch row.Kind {
			case "damage-resolved":
				var v struct {
					Origin struct {
						SourceID string `json:"sourceId"`
						TargetID string `json:"targetId"`
					}
					Unshielded, Absorbed, ActualLoss int64
					Incoming                         []json.RawMessage
				}
				if err = json.Unmarshal(row.Data, &v); err != nil {
					t.Fatal(err)
				}
				if row.Tick == 6 && v.Origin.SourceID == "d.kirsa" && v.Origin.TargetID == "a.iven" {
					opening = true
					if v.Unshielded != 16 || v.Absorbed != 10 || v.ActualLoss != 6 || len(v.Incoming) != 2 {
						t.Fatalf("bad real opening %+v", v)
					}
				}
			case "cast":
				var cast struct {
					Transition string
					SkillID    string
				}
				if err = json.Unmarshal(row.Data, &cast); err != nil {
					t.Fatal(err)
				}
				if cast.Transition == "released" {
					seen[cast.SkillID] = true
				}
			}
		}
		for _, skill := range []string{"furnace-knell", "chord-bridge", "seam-snip", "afterglass-embers"} {
			if !seen[skill] {
				t.Fatalf("missing actual secondary release %s", skill)
			}
		}
		if !opening || kinds["move"] == 0 || kinds["status"] == 0 || (i == 1 && kinds["reaction"] == 0) || kinds["hp-settled"] == 0 || kinds["energy-settled"] == 0 {
			t.Fatal("incomplete real trace", kinds)
		}
		for _, private := range []string{`"seed"`, `"gear"`, `"loadout"`, `"profileId"`, `"reward"`} {
			if bytes.Contains(raw, []byte(private)) {
				t.Fatal("private material in result", private)
			}
		}
		t.Logf("ACTUAL_WORLD fixture=%d ticks=%d events=%d bytes=%d SHA256=%x outcome=%s kinds=%v", i+1, out.EndTick+1, len(out.Events), len(raw), sha256.Sum256(raw), out.Outcome, kinds)
		if dir := os.Getenv("EFFECTS_TEST_REPLAY_DIR"); dir != "" {
			if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("world-%d.json", i+1)), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Logf("four actual autonomous simulations including repeat in %s", time.Since(start))
}

func TestRejectUnreviewedTrainingCatalog(t *testing.T) {
	var inputs [5][]byte
	for i, p := range testPaths() {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		inputs[i] = b
	}
	for i := range inputs {
		var sources Sources
		for j, b := range inputs {
			if i == j {
				b = append(bytes.Clone(b), ' ')
			}
			sources[j] = bytes.NewReader(b)
		}
		if _, err := Load(sources); err == nil {
			t.Fatal("accepted modified pinned file", i)
		}
	}
}
func TestProductTrainingHandlerRejectsNoAccount(t *testing.T) {
	e, err := LoadPaths(testPaths())
	if err != nil {
		t.Fatal(err)
	}
	handler := e.Handler(entropy(), 1)
	raw, err := json.Marshal(fixtures()[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.Replace(string(raw), "\"iven\"", "\"tesra\"", 1), strings.Replace(string(raw), "{", "{\"seed\":\"0000000000000042\",", 1)} {
		req := httptest.NewRequest("POST", api.EffectsTrainingPath, strings.NewReader(bad))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code < 400 || rec.Code >= 500 || rec.Header().Get("Set-Cookie") != "" {
			t.Fatal("bad request accepted", rec.Code)
		}
	}
}

// The reader applies only settled resource and movement rows. Check every
// reconstructed participant against independently exposed terminal world
// state; a correctly shaped but incomplete proof stream cannot pass.
func TestReplaySettlementsReconstructFinalWorld(t *testing.T) {
	e, err := LoadPaths(testPaths())
	if err != nil {
		t.Fatal(err)
	}
	type view struct {
		hp, energy int64
		pos        replay.Position
	}
	for _, q := range fixtures() {
		a, err := trial.CanonicalTeam(q.Attackers, e.HasHero)
		if err != nil {
			t.Fatal(err)
		}
		d, err := trial.CanonicalTeam(q.Defenders, e.HasHero)
		if err != nil {
			t.Fatal(err)
		}
		load, err := e.roster.Resolve(a, d, e.kits.Secondaries())
		if err != nil {
			t.Fatal(err)
		}
		w, err := world.Simulate(t.Context(), e.kits.Effects(), load, "0000000000000042")
		if err != nil {
			t.Fatal(err)
		}
		r, err := replay.Build("b-000102030405060708090a0b0c0d0e0f", e.snapshot, w)
		if err != nil {
			t.Fatal(err)
		}
		state := map[string]view{}
		for _, f := range r.InitialFighters {
			state[f.FighterID] = view{f.HP, f.Energy, f.Position}
		}
		for _, row := range r.Events {
			switch p := row.Data.(type) {
			case replay.HPSettlement:
				x := state[p.TargetID]
				if x.hp != p.Before {
					t.Fatal("HP discontinuity")
				}
				x.hp = p.After
				state[p.TargetID] = x
			case replay.EnergySettlement:
				x := state[p.ActorID]
				if x.energy != p.Before {
					t.Fatal("energy discontinuity")
				}
				x.energy = p.After
				state[p.ActorID] = x
			case replay.Move:
				x := state[p.ActorID]
				if x.pos != p.From {
					t.Fatal("movement discontinuity")
				}
				x.pos = p.To
				state[p.ActorID] = x
			}
		}
		for _, f := range w.Final {
			want := view{f.Actor.HP, f.Actor.Energy, replay.Position{X: f.Position.X, Y: f.Position.Y}}
			if state[f.Actor.ID] != want {
				t.Fatalf("replay terminal state differs for %s", f.Actor.ID)
			}
		}
		if r.Outcome != w.Outcome || r.EndTick != w.EndTick {
			t.Fatal("terminal metadata differs")
		}
	}
}
