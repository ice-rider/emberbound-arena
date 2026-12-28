package battle

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const wave2CatalogVersion = "roster.v1-shoal.v1-wave2.v1"

type wave2Hero struct {
	HeroID, Role string
	BaseStats    Stats
	Signature    Signature
}

type wave2Pick struct {
	Slot   uint8
	HeroID string
}

type wave2Case struct {
	ID                     string
	Seed                   uint64
	Level, Rank            int
	Gear                   []string
	MirrorExact, SwapSides bool
	Attacker, Defender     []wave2Pick
}

func readWave2JSON(t *testing.T, path string, out any) {
	t.Helper()
	raw, err := os.ReadFile("../../../content/" + path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
}

func wave2Heroes(t *testing.T) map[string]wave2Hero {
	t.Helper()
	var starter struct{ Heroes []wave2Hero }
	var shoal struct{ Recruits []wave2Hero }
	var wave struct {
		Heroes         []wave2Hero
		CatalogVersion string
	}
	readWave2JSON(t, "catalog/v1/roster.json", &starter)
	readWave2JSON(t, "acquisition/v1/pool.json", &shoal)
	readWave2JSON(t, "catalog/wave2/v1/extension.json", &wave)
	if len(starter.Heroes) != 10 || len(shoal.Recruits) != 3 || len(wave.Heroes) != 7 || wave.CatalogVersion != wave2CatalogVersion {
		t.Fatal("wave2 source shape changed")
	}
	out := make(map[string]wave2Hero, 20)
	for _, group := range [][]wave2Hero{starter.Heroes, shoal.Recruits, wave.Heroes} {
		for _, h := range group {
			if _, duplicate := out[h.HeroID]; duplicate || !h.Signature.valid() || !allowedRole(h.Role) {
				t.Fatalf("invalid/duplicate wave2 loadout: %s", h.HeroID)
			}
			out[h.HeroID] = h
		}
	}
	return out
}

func wave2Loadouts(t *testing.T, heroes map[string]wave2Hero, a, d []wave2Pick) []SkillLoadout {
	t.Helper()
	var all []SkillLoadout
	for side, team := range [][]wave2Pick{a, d} {
		if len(team) != 5 {
			t.Fatal("need exactly five")
		}
		seen := map[string]bool{}
		for _, pick := range team {
			h, ok := heroes[pick.HeroID]
			if !ok || seen[h.HeroID] {
				t.Fatalf("unknown/duplicate hero: %s", pick.HeroID)
			}
			seen[h.HeroID] = true
			all = append(all, SkillLoadout{
				Loadout: Loadout{Fighter: Fighter{ID: fmt.Sprintf("team%d-slot%d", side, pick.Slot), Side: Side(side), Slot: pick.Slot},
					HeroID: h.HeroID, Role: h.Role, Stats: h.BaseStats},
				Signature: h.Signature,
			})
		}
	}
	return all
}

type castRecord struct {
	release uint32
	targets []string
}

func validateWave2Replay(t *testing.T, result ResultV2, ls []SkillLoadout, casts map[string]int) {
	t.Helper()
	if result.CatalogVersion != wave2CatalogVersion || result.RulesVersion != RulesVersionV2 || result.EndTick > LastTick || len(result.Events) == 0 || len(result.Events) > MaxEvents || result.TickMS != TickMS {
		t.Fatal("invalid replay envelope")
	}
	if result.Reason != "elimination" && result.Reason != "time_limit" {
		t.Fatal(result.Reason)
	}
	if len(result.InitialFighters) != 10 {
		t.Fatal("invalid initial fighters")
	}
	hp, energy, maxHP := map[string]int{}, map[string]int{}, map[string]int{}
	loadouts := map[string]SkillLoadout{}
	for _, x := range ls {
		loadouts[x.ID] = x
	}
	for _, f := range result.InitialFighters {
		x, ok := loadouts[f.FighterID]
		if !ok || f.Energy != 0 || f.MaxEnergy != energyCap || f.HP != x.Stats.HP || f.MaxHP != f.HP {
			t.Fatal("not zero-energy base roster")
		}
		hp[f.FighterID], maxHP[f.FighterID], energy[f.FighterID] = f.HP, f.MaxHP, 0
	}
	liveCast := map[string]castRecord{}
	active := map[string]bool{}
	defeated := map[string]bool{}
	var beforeEnergy int
	var lastTick uint32
	for i, ev := range result.Events {
		if ev.Seq != i || ev.Tick < lastTick || ev.Tick > result.EndTick {
			t.Fatalf("non-monotone replay at %d", i)
		}
		lastTick = ev.Tick
		if ev.Actor != "" {
			if _, ok := loadouts[ev.Actor]; !ok {
				t.Fatalf("unknown actor %s", ev.Actor)
			}
		}
		if ev.Target != "" {
			if _, ok := loadouts[ev.Target]; !ok {
				t.Fatalf("unknown target %s", ev.Target)
			}
		}
		key := ev.Actor + "/" + ev.Skill
		release := func() {
			c, ok := liveCast[key]
			if !ok || c.release != ev.Tick || !slices.Contains(c.targets, ev.Target) {
				t.Fatalf("unannounced or retargeted impact: %+v", ev)
			}
		}
		switch ev.Kind {
		case "energy":
			if ev.Value == nil || *ev.Value < 0 || *ev.Value > energyCap {
				t.Fatalf("energy bound: %+v", ev)
			}
			beforeEnergy = energy[ev.Target]
			energy[ev.Target] = *ev.Value
		case "cast":
			if ev.WindupTicks == 0 || ev.RecoveryTicks == 0 || len(ev.Targets) == 0 || hp[ev.Actor] == 0 {
				t.Fatal("invalid cast")
			}
			x := loadouts[ev.Actor]
			ally := false
			if ev.Skill != "basic" {
				if ev.Skill != x.Signature.ID || i == 0 {
					t.Fatal("wrong signature")
				}
				prev := result.Events[i-1]
				if prev.Kind != "energy" || prev.Target != ev.Actor || prev.Tick != ev.Tick || prev.Value == nil || *prev.Value != 0 || beforeEnergy != energyCap {
					t.Fatalf("signature did not spend 100 starting from cap: %+v", ev)
				}
				ally = x.Signature.Effect == "guard" || x.Signature.Effect == "heal" || x.Signature.Effect == "energize"
				casts[ev.Skill]++
			}
			seen := map[string]bool{}
			for _, target := range ev.Targets {
				y, ok := loadouts[target]
				if !ok || hp[target] == 0 || seen[target] || (x.Side == y.Side) != ally {
					t.Fatalf("illegal cast destination: %+v", ev)
				}
				seen[target] = true
			}
			liveCast[key] = castRecord{ev.Tick + ev.WindupTicks, ev.Targets}
		case "damage", "heal":
			release()
			if ev.Amount <= 0 || hp[ev.Target] <= 0 {
				t.Fatalf("damage/heal on zero HP or amount: %+v", ev)
			}
			sameSide := loadouts[ev.Actor].Side == loadouts[ev.Target].Side
			if sameSide != (ev.Kind == "heal") {
				t.Fatalf("illegal HP relation: %+v", ev)
			}
			if ev.Kind == "heal" {
				hp[ev.Target] += ev.Amount
			} else {
				hp[ev.Target] -= ev.Amount
			}
			if hp[ev.Target] < 0 || hp[ev.Target] > maxHP[ev.Target] {
				t.Fatalf("HP bound: %+v", ev)
			}
		case "effect_applied":
			release()
			k := ev.Target + "/" + ev.Effect
			if active[k] || ev.UntilTick <= ev.Tick || ev.Amount <= 0 {
				t.Fatalf("stacked/invalid effect: %+v", ev)
			}
			if ev.Effect == "control" && ev.Skill != "plumb-mark" {
				t.Fatalf("unexpected control overlay: %+v", ev)
			}
			active[k] = true
		case "effect_ended":
			k := ev.Target + "/" + ev.Effect
			if !active[k] {
				t.Fatalf("effect ended without active application: %+v", ev)
			}
			delete(active, k)
		case "shield_absorb":
			release()
			if !active[ev.Target+"/shield"] || ev.Remaining == nil || *ev.Remaining != 0 {
				t.Fatalf("invalid shield consume: %+v", ev)
			}
		case "defeat":
			if defeated[ev.Target] || hp[ev.Target] != 0 {
				t.Fatalf("invalid defeat: %+v", ev)
			}
			defeated[ev.Target] = true
		case "move":
			if ev.From == nil || ev.To == nil || !inside(*ev.From) || !inside(*ev.To) {
				t.Fatal("invalid move")
			}
		default:
			t.Fatalf("unexpected event: %s", ev.Kind)
		}
	}
	if len(active) != 0 {
		t.Fatal("active effects retained after completion")
	}
	count := [2]int{}
	for id, value := range hp {
		if value > 0 {
			count[loadouts[id].Side]++
		} else if !defeated[id] {
			t.Fatalf("zero HP without defeat: %s", id)
		}
	}
	want := "draw"
	if count[Attacker] > 0 && count[Defender] == 0 {
		want = "attacker_win"
	}
	if count[Defender] > 0 && count[Attacker] == 0 {
		want = "defender_win"
	}
	if result.Outcome != want {
		t.Fatalf("outcome %s vs %s", result.Outcome, want)
	}
}

func mirrorWave2Result(r ResultV2) ResultV2 {
	r.InitialFighters = slices.Clone(r.InitialFighters)
	r.Events = slices.Clone(r.Events)
	mirror := func(p Position) Position { return Position{fieldWidth - 1 - p.X, p.Y} }
	for i, x := range r.InitialFighters {
		if x.Side == "attacker" {
			x.Side = "defender"
		} else {
			x.Side = "attacker"
		}
		x.Position = mirror(x.Position)
		r.InitialFighters[i] = x
	}
	for i, e := range r.Events {
		if e.From != nil {
			p := mirror(*e.From)
			e.From = &p
		}
		if e.To != nil {
			p := mirror(*e.To)
			e.To = &p
		}
		r.Events[i] = e
	}
	switch r.Outcome {
	case "attacker_win":
		r.Outcome = "defender_win"
	case "defender_win":
		r.Outcome = "attacker_win"
	}
	return r
}

func wave2FirstDefeat(r ResultV2, ls []SkillLoadout) string {
	heroes := map[string]string{}
	damage := map[string]EventV2{}
	for _, l := range ls {
		heroes[l.ID] = l.HeroID
	}
	for _, e := range r.Events {
		if e.Kind == "damage" {
			damage[e.Target] = e
		}
		if e.Kind == "defeat" {
			d := damage[e.Target]
			return fmt.Sprintf("tick=%d target=%s/%s lastHit=%s/%s skill=%s amount=%d", e.Tick, e.Target, heroes[e.Target], d.Actor, heroes[d.Actor], d.Skill, d.Amount)
		}
	}
	return "no defeat"
}

func TestWave2MatchMatrix(t *testing.T) {
	heroes := wave2Heroes(t)
	var matrix struct {
		CatalogVersion string
		Cases          []wave2Case
	}
	readWave2JSON(t, "catalog/wave2/v1/matrix.json", &matrix)
	if matrix.CatalogVersion != wave2CatalogVersion || len(matrix.Cases) != 100 {
		t.Fatal("bad matrix")
	}
	coverage, castCounts, outcomes := map[string]int{}, map[string]int{}, map[string]int{}
	mirroredOutcomes := map[string]int{}
	fastestTick := LastTick + 1
	fastest := "none"
	seen := map[string]bool{}
	exact := 0
	maxEvents := 0
	for _, c := range matrix.Cases {
		t.Run(c.ID, func(t *testing.T) {
			if c.Level != 1 || c.Rank != 0 || len(c.Gear) != 0 || !c.SwapSides {
				t.Fatal("non-equal budget")
			}
			var team [teamSize]string
			for _, p := range c.Attacker {
				team[p.Slot-1] = p.HeroID
				coverage[p.HeroID]++
			}
			k := strings.Join(team[:], "/")
			if seen[k] {
				t.Fatal("duplicate ordered formation")
			}
			seen[k] = true
			if c.MirrorExact {
				exact++
			}
			ls := wave2Loadouts(t, heroes, c.Attacker, c.Defender)
			id := strings.ToLower(c.ID)
			refs := Refs{RulesVersionV2, wave2CatalogVersion, "snapshot-" + id}
			req := Request{refs, fmt.Sprintf("%016x", c.Seed)}
			run := func(x []SkillLoadout) ResultV2 {
				r, err := SimulateV2(req, refs, x, "battle-"+id)
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			first := run(ls)
			validateWave2Replay(t, first, ls, castCounts)
			maxEvents = max(maxEvents, len(first.Events))
			outcomes[first.Outcome]++
			outcomes[first.Reason]++
			if first.Outcome != "draw" && first.EndTick < fastestTick {
				fastestTick = first.EndTick
				fastest = fmt.Sprintf("%s %s tick=%d %s", c.ID, first.Outcome, first.EndTick, wave2FirstDefeat(first, ls))
			}
			reordered := slices.Clone(ls)
			slices.Reverse(reordered)
			if replay := run(reordered); !reflect.DeepEqual(first, replay) {
				t.Fatal("repeat changed replay with reordered input")
			}
			mirrored := slices.Clone(ls)
			for i := range mirrored {
				mirrored[i].Side = 1 - mirrored[i].Side
			}
			second := run(mirrored)
			validateWave2Replay(t, second, mirrored, castCounts)
			mirroredOutcomes[second.Outcome]++
			t.Logf("case %s seed=%016x original=%s reflected=%s endTick=%d events=%d exactFormation=%t", c.ID, c.Seed, first.Outcome, second.Outcome, first.EndTick, len(first.Events), c.MirrorExact)
			if c.MirrorExact {
				t.Logf("mirror %s: %s -> %s tick=%d; %s", c.ID, first.Outcome, second.Outcome, first.EndTick, wave2FirstDefeat(first, ls))
			}
			if want := mirrorWave2Result(first); !reflect.DeepEqual(want, second) {
				if len(want.Events) == len(second.Events) {
					for i, ev := range want.Events {
						if !reflect.DeepEqual(ev, second.Events[i]) {
							t.Fatalf("mirror differs at %d: %+v vs %+v", i, ev, second.Events[i])
						}
					}
				}
				t.Fatalf("mirror replay differs: %d vs %d events", len(want.Events), len(second.Events))
			}
		})
	}
	if len(seen) != 100 || exact != 10 || len(coverage) != 20 {
		t.Fatalf("coverage: forms=%d exact=%d heroes=%d", len(seen), exact, len(coverage))
	}
	for id, n := range coverage {
		if n < 10 {
			t.Fatalf("hero %s coverage %d", id, n)
		}
	}
	for _, id := range []string{"vorren", "mavira", "terrik", "ossin", "lumea", "radek", "tesra"} {
		if castCounts[heroes[id].Signature.ID] == 0 {
			t.Fatalf("no real cast for %s", id)
		}
	}
	if outcomes["attacker_win"] != mirroredOutcomes["defender_win"] || outcomes["defender_win"] != mirroredOutcomes["attacker_win"] || outcomes["draw"] != mirroredOutcomes["draw"] {
		t.Fatal("non-complementary reflected outcomes")
	}
	t.Logf("reflected outcomes: %v; shortest non-draw witness: %s", mirroredOutcomes, fastest)
	t.Logf("100 original + 100 exact reflected runs + 100 reordered determinism repeats; %d mirrored formations; max events %d; original outcomes %v; signature casts across 200 runs %v", exact, maxEvents, outcomes, castCounts)
}

func TestWave2ExactAllowlist(t *testing.T) {
	expected := map[string][]string{
		"guard":    {"front-ally", "single-ally-rear", "own-front-row", "wounded-ally"},
		"heal":     {"wounded-ally", "own-front-row", "single-ally-rear"},
		"physical": {"opposite-rear", "weak-enemy", "enemy-front", "enemy-front-row"},
		"arcane":   {"enemy-front-row", "enemy-front", "opposite-rear"},
		"drain":    {"opposite-rear", "enemy-front"},
		"energize": {"ready-ally"},
	}
	allTargets := []string{"front-ally", "single-ally-rear", "own-front-row", "wounded-ally", "opposite-rear", "weak-enemy", "enemy-front", "enemy-front-row", "ready-ally", "invalid"}
	for effect, allowed := range expected {
		for _, target := range allTargets {
			s := Signature{ID: "test", Effect: effect, Target: target, WindupTicks: 1, RecoveryTicks: 1, AttackBps: 10000}
			if effect == "drain" || effect == "energize" {
				s.AttackBps = 0
				s.EnergyPoints = 20
			}
			if s.valid() != slices.Contains(allowed, target) {
				t.Fatalf("unexpected allowlist %s/%s", effect, target)
			}
		}
	}
}

func createWave2World(t *testing.T, attacker []string) *skillWorld {
	t.Helper()
	heroes := wave2Heroes(t)
	toPicks := func(ids []string) []wave2Pick {
		var picks []wave2Pick
		for i, id := range ids {
			picks = append(picks, wave2Pick{uint8(i + 1), id})
		}
		return picks
	}
	ls := wave2Loadouts(t, heroes, toPicks(attacker), toPicks([]string{"brannoc", "neme", "vey", "elun", "kirsa"}))
	var plain []Loadout
	actors := map[string]*skillState{}
	for _, l := range ls {
		plain = append(plain, l.Loadout)
		actors[l.ID] = &skillState{signature: l.Signature}
	}
	w, _, err := newCombatWorld(Refs{}, plain)
	if err != nil {
		t.Fatal(err)
	}
	return &skillWorld{combatWorld: w, actors: actors}
}

func applyWave2Signature(w *skillWorld, u *combatant) {
	for _, target := range w.targets(u) {
		w.applySkill(10, u, target, w.actors[u.ID].signature)
	}
}

func TestWave2GoldenPairs(t *testing.T) {
	t.Run("two small shields versus one strong shield", func(t *testing.T) {
		for _, tc := range []struct {
			caster  string
			twoHits bool
			want    int
		}{
			{"vorren", true, 58}, {"orra", true, 100}, {"vorren", false, 69}, {"orra", false, 0},
		} {
			w := createWave2World(t, []string{"vorren", "orra", "iven", "mavira", "tesra"})
			a, b, e := w.byID["team0-slot1"], w.byID["team0-slot2"], w.byID["team1-slot1"]
			a.hp = a.Stats.HP - 200
			before := a.hp + b.hp
			if tc.caster == "vorren" {
				applyWave2Signature(w, a)
			} else {
				applyWave2Signature(w, b)
			}
			if tc.twoHits {
				w.hit(e, a, "basic", 100)
				w.hit(e, b, "basic", 100)
			} else {
				w.hit(e, a, "basic", 140)
			}
			w.flushHP()
			if got := before - a.hp - b.hp; got != tc.want {
				t.Fatalf("%s twoHits=%t: net damage %d want %d", tc.caster, tc.twoHits, got, tc.want)
			}
		}
	})
	t.Run("relative HP versus rear lane and self-selection", func(t *testing.T) {
		w := createWave2World(t, []string{"mavira", "orra", "vey", "iven", "tesra"})
		a, b, c, h := w.byID["team0-slot1"], w.byID["team0-slot2"], w.byID["team0-slot3"], w.byID["team0-slot4"]
		b.hp, c.hp = 300, 500
		if w.targets(a)[0] != c || w.targets(h)[0] != b {
			t.Fatal("wrong heal destinations")
		}
		applyWave2Signature(w, a)
		applyWave2Signature(w, h)
		w.flushHP()
		if b.hp != 507 || c.hp != 664 {
			t.Fatalf("heal HP %d/%d", b.hp, c.hp)
		}
		w = createWave2World(t, []string{"vey", "orra", "mavira", "iven", "tesra"})
		m := w.byID["team0-slot3"]
		if w.targets(m)[0] != m {
			t.Fatal("rear Mavira must target herself")
		}
	})
	t.Run("armor resistance counter", func(t *testing.T) {
		for _, x := range []struct{ attack, coefficient, defense, want int }{
			{121, 20000, 95, 124}, {121, 20000, 62, 149}, {119, 20000, 34, 177}, {119, 20000, 93, 123},
		} {
			if got := hitAmount(x.attack, x.coefficient, x.defense); got != x.want {
				t.Fatalf("damage %d want %d", got, x.want)
			}
		}
	})
}

func TestWave2EnergyAndTargetBoundaries(t *testing.T) {
	w := createWave2World(t, []string{"mavira", "vorren", "tesra", "ossin", "lumea"})
	m, v, q, o, l := w.byID["team0-slot1"], w.byID["team0-slot2"], w.byID["team0-slot3"], w.byID["team0-slot4"], w.byID["team0-slot5"]
	if len(w.targets(v)) != 2 || w.targets(m)[0] != q || w.targets(l)[0].Slot != 5 {
		t.Fatal("lane/row target mismatch")
	}
	l.hp = 1
	if w.targets(q)[0] != l {
		t.Fatal("guard must pick most wounded regardless of row")
	}
	front := w.targets(o)[0]
	w.actors[front.ID].energy = 60
	out := w.applySkill(10, o, front, w.actors[o.ID].signature)
	if len(out) != 1 || *out[0].Value != 32 || w.actors[front.ID].control != nil {
		t.Fatal("front drain must not add control")
	}
	// Once per effective HP-loss tick, not once per hit; no reward on defeat
	// or when a simultaneous heal cancels the damage.
	v.hp = 100
	e := w.byID["team1-slot1"]
	w.hit(e, v, "basic", 10)
	w.hit(e, v, "basic", 10)
	w.flushHP()
	if v.hp != 80 || w.actors[v.ID].energy != 4 {
		t.Fatal("effective loss energy once")
	}
	w.hit(e, v, "basic", 10)
	w.intents = append(w.intents, hpIntent{m, v, "heal", 10, true})
	w.flushHP()
	if v.hp != 80 || w.actors[v.ID].energy != 4 {
		t.Fatal("cancelled loss charged energy")
	}
	w.hit(e, v, "basic", 100)
	w.flushHP()
	if v.hp != 0 || w.actors[v.ID].energy != 4 {
		t.Fatal("defeated target charged energy")
	}
	// Front Mavira has no eligible rear when all living allies are front-row.
	q.hp, o.hp, l.hp = 0, 0, 0
	if targets := w.targets(m); len(targets) != 0 {
		t.Fatalf("empty rear retargeted: %v", targets)
	}
}
