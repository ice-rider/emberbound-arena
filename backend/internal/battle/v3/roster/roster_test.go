package roster

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/world"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

const root = "../../../../../"

var paths = []string{"content/catalog/v1/roster.json", "content/acquisition/v1/pool.json", "content/catalog/wave2/v1/extension.json"}

func raw(t testing.TB, p string) []byte {
	t.Helper()
	b, e := os.ReadFile(root + p)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func load(t testing.TB) *Roster {
	t.Helper()
	r, e := Load(bytes.NewReader(raw(t, paths[0])), bytes.NewReader(raw(t, paths[1])), bytes.NewReader(raw(t, paths[2])))
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func picks(ids []string) [5]trial.Pick {
	var out [5]trial.Pick
	for i, id := range ids {
		out[i] = trial.Pick{Slot: i + 1, HeroID: id}
	}
	return out
}
func TestAllTwentyCanonicalServerLoadouts(t *testing.T) {
	r := load(t)
	type hero struct {
		trialcatalog.Hero
		School effects.School
	}
	expected := map[string]hero{}
	for _, p := range paths {
		var d struct{ Heroes, Recruits []hero }
		if err := json.Unmarshal(raw(t, p), &d); err != nil {
			t.Fatal(err)
		}
		for _, h := range append(d.Heroes, d.Recruits...) {
			expected[h.HeroID] = h
		}
	}
	ids := r.IDs()
	if len(ids) != 20 || len(expected) != 20 {
		t.Fatal("wrong roster count")
	}
	c, err := r.BaselineCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for batch := 0; batch < 2; batch++ {
		p := ids[batch*10 : batch*10+10]
		loadouts, err := r.Resolve(picks(p[:5]), picks(p[5:]), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range loadouts {
			h := expected[l.Actor.HeroID]
			s := h.BaseStats
			if l.Actor.School != h.School || l.Role != h.Role || l.Signature != world.Signature(h.Signature) ||
				l.Actor.MaxHP != int64(s.HP) || l.Actor.Attack != int64(s.Attack) || l.Actor.Defense != int64(s.Defense) || l.Actor.Resistance != int64(s.Resistance) || l.IntervalTicks != uint32(s.IntervalTicks) || l.RangeBands != uint8(s.RangeBands) {
				t.Fatalf("altered source hero %s", h.HeroID)
			}
		}
		if _, err := world.New(c, loadouts, "0000000000000042"); err != nil {
			t.Fatal(err)
		}
	}
	schools := r.Schools()
	schools[ids[0]] = effects.Vault
	if r.Schools()[ids[0]] != expected[ids[0]].School {
		t.Fatal("school map aliased")
	}
	bad := raw(t, paths[0])
	bad[0] = ' '
	if _, err := Load(bytes.NewReader(bad), bytes.NewReader(raw(t, paths[1])), bytes.NewReader(raw(t, paths[2]))); err == nil {
		t.Fatal("modified canonical bytes accepted")
	}
}
func TestRealBaselineWorldReplayAndEnergy(t *testing.T) {
	r := load(t)
	c, err := r.BaselineCatalog()
	if err != nil {
		t.Fatal(err)
	}
	a := picks([]string{"iven", "orra", "neme", "vey", "saeli"})
	d := picks([]string{"kirsa", "elun", "brannoc", "drost", "tovrin"})
	loadouts, err := r.Resolve(a, d, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := world.Simulate(context.Background(), c, loadouts, "0000000000000042")
	if err != nil {
		t.Fatal(err)
	}
	slices.Reverse(loadouts)
	second, err := world.Simulate(context.Background(), c, loadouts, "0000000000000042")
	if err != nil || !reflect.DeepEqual(result, second) {
		t.Fatal("canonical full replay changes with input order")
	}
	type key struct {
		actor, skill string
		ordinal      uint32
	}
	casts := make(map[key]world.ActionEvent)
	positions := make(map[string]world.Position)
	hp, energy := make(map[string]int64), make(map[string]int64)
	for _, v := range result.Initial {
		positions[v.Actor.ID] = v.Position
		hp[v.Actor.ID] = v.Actor.HP
		energy[v.Actor.ID] = v.Actor.Energy
	}
	var moves, releases, signatures, authored, controls, shields int
	for i, tick := range result.Ticks {
		if tick.Tick != uint32(i) || tick.Effects.Tick != tick.Tick {
			t.Fatal("virtual tick mismatch")
		}
		for _, a := range tick.Actions {
			k := key{a.ActorID, a.SkillID, a.Ordinal}
			switch a.Kind {
			case world.Move:
				moves++
				if positions[a.ActorID] != a.From {
					t.Fatal("move from wrong cell")
				}
				positions[a.ActorID] = a.To
			case world.Cast:
				if _, ok := casts[k]; ok || a.ReleaseTick != tick.Tick+a.Windup {
					t.Fatal("duplicate/invalid cast")
				}
				casts[k] = a
			case world.Release, world.Cancel:
				declared, ok := casts[k]
				if !ok {
					t.Fatal("unmatched release/cancel")
				}
				delete(casts, k)
				if a.Kind == world.Release {
					releases++
					if a.Root == nil || a.Root.Tick != tick.Tick || a.Root.SkillID != a.SkillID || a.ReleaseTick != declared.ReleaseTick || tick.Tick != a.ReleaseTick {
						t.Fatal("release provenance mismatch")
					}
					if a.SkillID != "basic" {
						signatures++
					}
				}
				for _, target := range a.Targets {
					if !slices.Contains(declared.Targets, target) {
						t.Fatal("silent target reassignment")
					}
				}
			default:
				t.Fatal("unknown action event")
			}
		}
		for _, delta := range tick.Effects.Damage.Targets {
			if hp[delta.TargetID] != delta.BeforeHP || delta.AfterHP < 0 {
				t.Fatal("HP not authoritative")
			}
			hp[delta.TargetID] = delta.AfterHP
		}
		for _, e := range tick.Effects.Energy {
			if energy[e.ActorID] != e.Before || e.After < 0 || e.After > 100 {
				t.Fatalf("energy mismatch %+v", e)
			}
			energy[e.ActorID] = e.After
			for _, x := range e.Intrinsic {
				switch x.Kind {
				case effects.Regen:
					if e.Stage != effects.BoundaryEnergy || tick.Tick == 0 || tick.Tick%20 != 0 {
						t.Fatal("invalid regen")
					}
				case effects.SignatureCost:
					if e.Stage != effects.DeclarationEnergy || e.Before != 100 || e.After != 0 {
						t.Fatal("invalid signature cost")
					}
				case effects.BasicGain:
					if x.Key == nil || x.Points != 10 || e.Stage != effects.SettlementEnergy {
						t.Fatal("invalid basic gain")
					}
				case effects.LossGain:
					if x.Points != 4 || hp[e.ActorID] == 0 {
						t.Fatal("dead target loss gain")
					}
				}
			}
		}
		for _, hit := range tick.Effects.Damage.Hits {
			if hit.SkillID == "spillway" || hit.SkillID == "double-weft" {
				authored++
			}
		}
		for _, h := range tick.Effects.Damage.Heals {
			if h.SkillID == "double-weft" {
				authored++
			}
		}
		for _, st := range tick.Effects.StatusEvents {
			if st.Kind == "applied" && st.Status.Definition.Op == effects.Shield {
				shields++
			}
			if st.Kind == "applied" && st.Status.Definition.Op == effects.Control {
				controls++
			}
		}
		occupied := map[world.Position]bool{}
		for id, pos := range positions {
			if hp[id] == 0 {
				continue
			}
			if occupied[pos] {
				t.Fatalf("two living fighters at %+v", pos)
			}
			occupied[pos] = true
		}
	}
	if len(casts) != 0 || moves == 0 || releases == 0 || signatures == 0 || authored == 0 || shields == 0 {
		t.Fatalf("world insufficient evidence moves/releases/signatures/authored/shields %d/%d/%d/%d/%d", moves, releases, signatures, authored, shields)
	}
	if len(result.Ticks) != int(result.EndTick)+1 || !result.Ticks[len(result.Ticks)-1].Effects.Terminal {
		t.Fatal("terminal missing")
	}
	for _, a := range result.Final {
		if hp[a.Actor.ID] != a.Actor.HP || energy[a.Actor.ID] != a.Actor.Energy || positions[a.Actor.ID] != a.Position {
			t.Fatal("final state differs from ledger")
		}
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(encoded)
	if digest := hex.EncodeToString(sum[:]); digest != "bacec668ba72c663c09f8947ddc6dcd424ff9c842875db77403a2ab00f5cb1bd" {
		t.Fatalf("native/WASM internal baseline result diverged: %s", digest)
	}
	t.Logf("real baseline battle ticks=%d moves=%d releases=%d signatures=%d authored=%d shields=%d control=%d outcome=%s", len(result.Ticks), moves, releases, signatures, authored, shields, controls, result.Outcome)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got, err := world.Simulate(ctx, c, loadouts, "0000000000000042"); err == nil || len(got.Ticks) > 0 {
		t.Fatal("cancelled offline run returned result")
	}
}

func BenchmarkBaselineWorld(b *testing.B) {
	r := load(b)
	c, err := r.BaselineCatalog()
	if err != nil {
		b.Fatal(err)
	}
	a := picks([]string{"iven", "orra", "neme", "vey", "saeli"})
	d := picks([]string{"kirsa", "elun", "brannoc", "drost", "tovrin"})
	loads, err := r.Resolve(a, d, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := world.Simulate(context.Background(), c, loads, "0000000000000042")
		if err != nil || len(result.Ticks) != 542 || result.Outcome != "attacker" {
			b.Fatalf("baseline changed: %v", err)
		}
	}
}
