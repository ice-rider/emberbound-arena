package battle

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

type member struct {
	Slot   uint8
	HeroID string
}
type encounter struct {
	EncounterID                           string
	Baseline, CounterFormation, Defenders []member
}
type catalogFixture struct {
	CatalogVersion string
	TickMS         int
	Heroes         []struct {
		HeroID, Role string
		BaseStats    Stats
	}
	Encounters []encounter
}

func catalog(t *testing.T) catalogFixture {
	t.Helper()
	b, err := os.ReadFile("../../../content/catalog/v1/roster.json")
	if err != nil {
		t.Fatal(err)
	}
	var c catalogFixture
	if err = json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.CatalogVersion != "roster.v1" || c.TickMS != TickMS || len(c.Heroes) != 10 || len(c.Encounters) != 3 {
		t.Fatal("unexpected catalog inputs")
	}
	return c
}
func members(t *testing.T, c catalogFixture, a, d []member) []Loadout {
	t.Helper()
	var out []Loadout
	for side, team := range [][]member{a, d} {
		for _, m := range team {
			idx := slices.IndexFunc(c.Heroes, func(h struct {
				HeroID, Role string
				BaseStats    Stats
			}) bool {
				return h.HeroID == m.HeroID
			})
			if idx < 0 {
				t.Fatalf("unknown hero: %s", m.HeroID)
			}
			h := c.Heroes[idx]
			id := []string{"a.", "d."}[side] + m.HeroID
			out = append(out, Loadout{Fighter: Fighter{ID: id, Slot: m.Slot, Side: Side(side)}, HeroID: h.HeroID, Role: h.Role, Stats: h.BaseStats})
		}
	}
	return out
}

func TestDamageMatchesDesignVectors(t *testing.T) {
	for _, pair := range [][4]int{{100, 10000, 0, 100}, {100, 10000, 100, 50}, {100, 10000, 300, 25}, {80, 15000, 50, 80}, {1, 10000, 1000000, 1}, {1000000, 10000, 0, 1000000}} {
		if got := hitAmount(pair[0], pair[1], pair[2]); got != pair[3] {
			t.Fatalf("hit %v: got %d", pair, got)
		}
	}
}

// A deliberately isolated one-versus-one uses exactly the production phase order
// and Step implementation; the real public Simulate input still requires 5x5.
func TestDamageMonotoneBounded(t *testing.T) {
	for attack := 1; attack <= 1000; attack++ {
		for defense := 1; defense <= 1000; defense++ {
			base := hitAmount(attack, 10000, defense)
			if base < 1 || base > attack || hitAmount(attack+1, 10000, defense) < base || hitAmount(attack, 10000, defense+1) > base {
				t.Fatalf("damage monotonicity failed attack=%d defense=%d", attack, defense)
			}
		}
	}
}

func TestDuelSimultaneousKO(t *testing.T) {
	w := combatWorld{units: make([]combatant, 2), byID: map[string]*combatant{}}
	for i, id := range []string{"a", "b"} {
		l := Loadout{Fighter: Fighter{ID: id, Slot: 1, Side: Side(i)}, Role: "anchor", Stats: Stats{HP: 50, Attack: 100, Defense: 100, IntervalTicks: 4, RangeBands: 1}}
		w.units[i] = combatant{Loadout: l, pos: Position{5 + i, 3}, hp: 50}
		w.byID[id] = &w.units[i]
	}
	var kinds []EventKind
	for tick := range uint32(3) {
		for _, phase := range []Phase{Status, Declare, Resolve, Defeats} {
			for i := range w.units {
				ev := w.Step(Turn{Tick: tick, Phase: phase, Fighter: w.units[i].Fighter}, nil)
				for _, e := range ev {
					kinds = append(kinds, e.Kind)
				}
			}
		}
	}
	want := []EventKind{Cast, Cast, Impact, Impact, KO, KO}
	if !slices.Equal(kinds, want) || !w.Eliminated() || w.outcome() != "draw" {
		t.Fatalf("duel: %v %s", kinds, w.outcome())
	}
}

func TestTacticalBandsAndReachableFallback(t *testing.T) {
	c := catalog(t)
	e := c.Encounters[0]
	w := combatWorld{}
	for _, l := range members(t, c, e.Baseline, e.Defenders) {
		w.units = append(w.units, combatant{Loadout: l, pos: origin(l.Fighter), hp: l.Stats.HP})
	}
	u := &w.units[0]
	u.Role = "raider"
	u.Stats.RangeBands = 3
	// An intact own flank protects its rear, even from a raider.
	if target := w.choose(u); target == nil || target.Slot != 1 {
		t.Fatalf("intact flank: %v", target)
	}
	leftFront := &w.units[5]
	leftFront.hp = 0
	if target := w.choose(u); target == nil || target.Slot != 3 {
		t.Fatalf("broken own flank: %v", target)
	}
	// Band 2 cannot enter the exposed rear while either front stands.
	u.Stats.RangeBands = 2
	if target := w.choose(u); target == nil || target.Slot != 2 {
		t.Fatalf("band 2 other front: %v", target)
	}
	// A band-1 unit without its own front seeks nearest reachable enemy.
	u.Stats.RangeBands = 1
	u.pos = Position{9, 3}
	w.units[6].pos = Position{12, 6}
	w.units[7].pos = Position{10, 3}
	if target := w.choose(u); target == nil || target.Slot != 3 {
		t.Fatalf("band 1 fallback: %v", target)
	}
	// Reachable preferred target takes precedence over a closer fallback;
	// but a cell that cannot be approached at all is never selected.
	u.Stats.RangeBands = 1
	u.pos = Position{0, 0}
	leftFront.hp = 50
	leftFront.pos = Position{12, 6}
	w.units[6].pos = Position{1, 1}
	w.units[7].pos = Position{1, 0}
	w.units[8].pos = Position{0, 1}
	if target := w.choose(u); target == nil || target.ID != "d.drost" {
		t.Fatalf("blocked own front should fall back to adjacent enemy: %v", target)
	}
	if _, ok := w.nextStep(u, leftFront); ok {
		t.Fatal("moved through occupied cells")
	}
}

func TestCombatTimeoutAndInvalidLoadout(t *testing.T) {
	c := catalog(t)
	e := c.Encounters[0]
	units := members(t, c, e.Baseline, e.Defenders)
	in, _ := setup()
	for i := range units {
		units[i].Stats.HP = 1000000
		units[i].Stats.Attack = 1
	}
	o, err := Simulate(in, in.Refs, units)
	if err != nil || o.Reason != "time_limit" || o.EndTick != LastTick || o.Outcome != "draw" {
		t.Fatalf("timeout: reason=%s tick=%d result=%s err=%v", o.Reason, o.EndTick, o.Outcome, err)
	}
	for _, idx := range []int{0, 1} {
		bad := slices.Clone(units)
		if idx == 0 {
			bad[2].Slot = 9
		} else {
			bad[2].Stats.RangeBands = 4
		}
		if _, err := Simulate(in, in.Refs, bad); err == nil {
			t.Fatal("accepted invalid loadout", idx)
		}
	}
}

type summary struct {
	Match, Variant, Outcome        string
	End                            uint32
	Moves, Casts, Impacts, Defeats int
}

func verifyLedger(t *testing.T, units []Loadout, r CombatResult) summary {
	t.Helper()
	hp := map[string]int{}
	pos := map[string]Position{}
	active := map[string]bool{}
	for _, u := range units {
		hp[u.ID] = u.Stats.HP
		pos[u.ID] = origin(u.Fighter)
		active[u.ID] = true
	}
	s := summary{Outcome: r.Outcome, End: r.EndTick}
	for i, entry := range r.Events {
		e := entry.Event
		if entry.Seq != i || entry.Tick > r.EndTick || !active[e.Actor] {
			t.Fatalf("bad event %d: %+v", i, entry)
		}
		switch e.Kind {
		case Move:
			s.Moves++
			if e.From != pos[e.Actor] || distance(e.From, e.To) != 1 || !inside(e.To) {
				t.Fatalf("invalid step %+v", e)
			}
			for id, p := range pos {
				if active[id] && p == e.To {
					t.Fatalf("occupied: %+v", e)
				}
			}
			pos[e.Actor] = e.To
		case Cast:
			s.Casts++
			if hp[e.Target] <= 0 || e.Windup == 0 || e.Recovery == 0 {
				t.Fatalf("invalid cast %+v", e)
			}
		case Impact:
			s.Impacts++
			if hp[e.Target] != e.BeforeHP || e.Amount <= 0 || e.BeforeHP-e.Amount != e.AfterHP || e.AfterHP < 0 {
				t.Fatalf("invalid impact %+v", e)
			}
			hp[e.Target] = e.AfterHP
		case KO:
			s.Defeats++
			if hp[e.Actor] != 0 {
				t.Fatal("living KO", e.Actor)
			}
			active[e.Actor] = false
		default:
			t.Fatal("unknown event", e.Kind)
		}
	}
	if s.Moves == 0 || s.Casts == 0 || s.Impacts == 0 || s.Defeats < 5 || r.Reason != "elimination" {
		t.Fatalf("incomplete encounter: %+v", s)
	}
	return s
}
func TestCatalogEncountersGolden(t *testing.T) {
	c := catalog(t)
	in, _ := setup()
	var summaries []summary
	for _, e := range c.Encounters {
		for j, a := range [][]member{e.Baseline, e.CounterFormation} {
			units := members(t, c, a, e.Defenders)
			r, err := Simulate(in, in.Refs, units)
			if err != nil {
				t.Fatal(err)
			}
			s := verifyLedger(t, units, r)
			s.Match = e.EncounterID
			s.Variant = []string{"baseline", "counter"}[j]
			summaries = append(summaries, s)
			slices.Reverse(units)
			r2, err := Simulate(in, in.Refs, units)
			if err != nil || r.Outcome != r2.Outcome || r.EndTick != r2.EndTick || r.Reason != r2.Reason || !slices.Equal(r.Events, r2.Events) {
				t.Fatal("unordered inputs changed result")
			}
		}
	}
	got, err := json.MarshalIndent(summaries, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/basic-encounters.json")
	if err != nil || !bytes.Equal(got, bytes.TrimSpace(want)) {
		t.Fatalf("basic-only roster golden mismatch:\n%s\n%v", got, err)
	}
}

// Both sides keep identical IDs, equipment and stats in both runs. Only allied
// formation slots change. No outcome fixture is fed into the simulator.
func TestSameHeroesDifferentFormationChangesWinner(t *testing.T) {
	c := catalog(t)
	e := c.Encounters[2]
	in, _ := setup()
	matrix := []struct {
		formation []member
		outcome   string
	}{
		{e.Baseline, "attacker"},
		{[]member{{1, "vey"}, {2, "iven"}, {3, "orra"}, {4, "brannoc"}, {5, "saeli"}}, "defender"},
	}
	for _, row := range matrix {
		x, err := Simulate(in, in.Refs, members(t, c, row.formation, e.Defenders))
		if err != nil || x.Outcome != row.outcome {
			t.Fatalf("formation %v: outcome %s, error %v", row.formation, x.Outcome, err)
		}
	}
}

// IDs, priorities, equipment and slots remain attached to each fighter. Only
// team labels are swapped. A mirrored combat outcome should follow the team.
func TestCombatSideSwap(t *testing.T) {
	c := catalog(t)
	e := c.Encounters[2]
	in, _ := setup()
	u := members(t, c, e.Baseline, e.Defenders)
	baseline, err := Simulate(in, in.Refs, u)
	if err != nil || baseline.Outcome != "attacker" {
		t.Fatalf("baseline: %s %v", baseline.Outcome, err)
	}
	for i := range u {
		u[i].Side = Defender - u[i].Side
	}
	mirror, err := Simulate(in, in.Refs, u)
	if err != nil || mirror.Outcome != "defender" || mirror.EndTick != baseline.EndTick {
		t.Fatalf("mirrored: %s %d vs %d: %v", mirror.Outcome, mirror.EndTick, baseline.EndTick, err)
	}
}
