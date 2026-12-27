package battle

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func skillsRoster(t *testing.T, a, d []member) []SkillLoadout {
	t.Helper()
	b, err := os.ReadFile("../../../content/catalog/v1/roster.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Heroes []struct {
			HeroID    string
			Signature Signature
		}
	}
	if err = json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	sig := map[string]Signature{}
	for _, h := range data.Heroes {
		sig[h.HeroID] = h.Signature
	}
	var out []SkillLoadout
	for _, l := range members(t, catalog(t), a, d) {
		out = append(out, SkillLoadout{l, sig[l.HeroID]})
	}
	return out
}
func skillsRun(t *testing.T, ls []SkillLoadout) ResultV2 {
	t.Helper()
	refs := Refs{RulesVersionV2, "roster.v1", "snapshot-example"}
	r, e := SimulateV2(Request{refs, "0000000000000011"}, refs, ls, "battle-example")
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func goldenRoster(t *testing.T) []SkillLoadout {
	t.Helper()
	c := catalog(t)
	e := c.Encounters[0]
	ls := skillsRoster(t, e.Baseline, e.Defenders)
	// Minimal defender HP for isolated validation and skill-state tests.
	for i := range ls {
		if ls[i].Side == Defender {
			ls[i].Stats.HP = 1
		}
	}
	return ls
}
func TestSharedPublicReplay(t *testing.T) {
	c := catalog(t)
	encounter := c.Encounters[0]
	r := skillsRun(t, skillsRoster(t, encounter.Baseline, encounter.Defenders))
	want, e := os.ReadFile("../../../contracts/battle/v2/examples/result.json")
	if e != nil {
		t.Fatal(e)
	}
	got, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	var compact bytes.Buffer
	if e = json.Compact(&compact, want); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(got, compact.Bytes()) {
		t.Fatal("wire replay differs from shared fixture")
	}
}
func TestSkillRosterDeterministic(t *testing.T) {
	c := catalog(t)
	seen := map[string]bool{}
	for _, e := range c.Encounters {
		for _, pick := range [][]member{e.Baseline, e.CounterFormation} {
			ls := skillsRoster(t, pick, e.Defenders)
			r := skillsRun(t, ls)
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			slices.Reverse(ls)
			again, err := json.Marshal(skillsRun(t, ls))
			if err != nil || !bytes.Equal(b, again) {
				t.Fatal("array order changed replay")
			}
			for _, ev := range r.Events {
				if ev.Kind == "cast" {
					seen[ev.Skill] = true
				}
			}
			if r.EndTick > LastTick || len(r.Events) == 0 {
				t.Fatal("missing or unbounded replay")
			}
		}
	}
	if len(seen) != 11 {
		t.Fatalf("expected all ten signatures plus basics, got %v", seen)
	}
}
func TestV2RejectsMixedInputs(t *testing.T) {
	ls := goldenRoster(t)
	refs := Refs{RulesVersionV2, "roster.v1", "snapshot-example"}
	for _, tc := range []string{"old-rules", "bad-id", "negative-energy", "unknown-effect", "wrong-relation", "wrong-count", "bad-stats"} {
		copyLS := slices.Clone(ls)
		id := "battle"
		r := refs
		switch tc {
		case "old-rules":
			r.Rules = RulesVersion
		case "bad-id":
			id = "!!!"
		case "negative-energy":
			copyLS[0].Signature.EnergyPoints = -1
		case "unknown-effect":
			copyLS[0].Signature.Effect = "resurrect"
		case "wrong-relation":
			copyLS[0].Signature.Target = "ready-ally"
		case "wrong-count":
			copyLS = copyLS[:9]
		case "bad-stats":
			copyLS[0].Stats.HP = -1
		}
		if _, e := SimulateV2(Request{r, "0000000000000001"}, r, copyLS, id); e == nil {
			t.Fatal(tc)
		}
	}
}
func makeSkillWorld(t *testing.T) *skillWorld {
	ls := goldenRoster(t)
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
func TestEnergyThresholdAndControlWindow(t *testing.T) {
	for _, start := range []int{0, 99, 100, 106} {
		w := makeSkillWorld(t)
		u := &w.units[0]
		w.charge(u.ID, start)
		first := w.Step(Turn{Tick: 1, Phase: Declare, Fighter: u.Fighter}, nil)
		second := w.Step(Turn{Tick: 1, Phase: Declare, Fighter: u.Fighter}, nil)
		spends := 0
		for _, ev := range append(first, second...) {
			if ev.Kind == "energy" && *ev.Value == 0 {
				spends++
			}
		}
		if (start >= 100 && spends != 1) || (start < 100 && spends != 0) {
			t.Fatalf("start %d: spent %d times", start, spends)
		}
	}
	w := makeSkillWorld(t)
	u, v := &w.units[0], &w.units[5]
	s := w.actors[v.ID]
	s.energy = 100
	w.applyEffect(u, v, "plumb-mark", "control", 1, 10)
	for _, ev := range w.Step(Turn{Tick: 9, Phase: Declare, Fighter: v.Fighter}, nil) {
		if ev.Kind == "cast" && ev.Skill != "basic" {
			t.Fatal("signature during control")
		}
	}
	out := w.Step(Turn{Tick: 10, Phase: Status, Fighter: v.Fighter}, nil)
	if len(out) != 1 || out[0].Reason != "expired" || s.control != nil {
		t.Fatal(out)
	}
	// Filling energy again within cooldown cannot declare a second signature.
	s.nextSkill = 99
	v.pending = nil
	v.nextAction = 0
	for _, ev := range w.Step(Turn{Tick: 11, Phase: Declare, Fighter: v.Fighter}, nil) {
		if ev.Kind == "cast" && ev.Skill != "basic" {
			t.Fatal("cooldown ignored")
		}
	}
}
func TestShieldDamageHealGoldenChain(t *testing.T) {
	w := makeSkillWorld(t)
	guard, healer, striker := &w.units[1], &w.units[0], &w.units[5]
	guard.Stats.Attack = 100
	guard.hp = guard.Stats.HP - 100
	var ev []EventV2
	ev = append(ev, w.applySkill(10, guard, guard, Signature{ID: "brace", Effect: "guard", AttackBps: 10000})...)
	ev = append(ev, w.hit(striker, guard, "basic", 130)...)
	ev = append(ev, w.flushHP()...)
	ev = append(ev, w.applySkill(15, healer, guard, Signature{ID: "mend", Effect: "heal", AttackBps: 10000})...)
	ev = append(ev, w.flushHP()...)
	var kinds []string
	for _, e := range ev {
		kinds = append(kinds, e.Kind)
	}
	if !slices.Equal(kinds, []string{"effect_applied", "shield_absorb", "effect_ended", "damage", "energy", "heal"}) || ev[1].Amount != 100 || ev[3].Amount != 30 || ev[5].Amount != healer.Stats.Attack {
		t.Fatal(ev)
	}
	guard.hp = 0
	if healed := w.applySkill(16, healer, guard, Signature{ID: "mend", Effect: "heal", AttackBps: 10000}); len(healed) != 0 || guard.hp != 0 {
		t.Fatal("resurrection")
	}
}

func TestRefreshAndNaturalEnds(t *testing.T) {
	w := makeSkillWorld(t)
	caster, v := &w.units[0], &w.units[5]
	sig := Signature{ID: "plumb-mark", Effect: "drain", EnergyPoints: 25}
	w.charge(v.ID, 80)
	first := w.applySkill(10, caster, v, sig)
	if len(first) != 2 || *first[0].Value != 55 || first[1].Effect != "control" || first[1].UntilTick != 30 {
		t.Fatal(first)
	}
	refresh := w.applySkill(15, caster, v, sig)
	if len(refresh) != 3 || *refresh[0].Value != 30 || refresh[1].Reason != "replaced" || refresh[2].UntilTick != 35 {
		t.Fatal(refresh)
	}
	expired := w.Step(Turn{Tick: 35, Phase: Status, Fighter: v.Fighter}, nil)
	if len(expired) != 1 || expired[0].Reason != "expired" || expired[0].Actor != caster.ID {
		t.Fatal(expired)
	}
	// The control overlay is versioned by signature ID, not attached to any drain.
	sig.ID = "other-drain"
	out := w.applySkill(40, caster, v, sig)
	if len(out) != 1 || out[0].Kind != "energy" || w.actors[v.ID].control != nil {
		t.Fatal(out)
	}
	w.applyEffect(caster, v, "brace", "shield", 10, 50)
	shield := w.applyEffect(caster, v, "brace", "shield", 30, 60)
	if len(shield) != 2 || shield[0].Reason != "replaced" || shield[1].Amount != 30 {
		t.Fatal(shield)
	}
	tail := w.Step(Turn{Tick: 60, Phase: Status, Fighter: v.Fighter}, nil)
	if len(tail) == 0 || tail[0].Reason != "expired" || tail[0].Effect != "shield" {
		t.Fatal(tail)
	}
}
func TestFormationOnlyFlipsOutcome(t *testing.T) {
	c := catalog(t)
	e := c.Encounters[0]
	base := skillsRoster(t, e.Baseline, e.Defenders)
	other := skillsRoster(t, e.CounterFormation, e.Defenders)
	for _, x := range base {
		idx := slices.IndexFunc(other, func(y SkillLoadout) bool { return x.ID == y.ID })
		if idx < 0 {
			t.Fatal("roster changed")
		}
		y := other[idx]
		y.Slot = x.Slot
		if x != y {
			t.Fatal("more than formation changed", x.ID)
		}
	}
	a, b := skillsRun(t, base), skillsRun(t, other)
	if a.Outcome != "attacker_win" || b.Outcome != "defender_win" {
		t.Fatalf("formation control: %s vs %s", a.Outcome, b.Outcome)
	}
}

func TestAccumulatedHPSameTick(t *testing.T) {
	// Resolve through Step, deliberately swap ID ordering, not just queue order.
	for _, tc := range []struct {
		name                              string
		start, attack, mend, want, shield int
	}{
		{"survives", 40, 60, 40, 20, 0},
		{"full_hp", 100, 60, 40, 80, 0},
		{"clamp_high", 80, 10, 40, 100, 0},
		{"clamp_low", 40, 100, 20, 0, 0},
		{"zero_net", 40, 70, 70, 40, 0},
		{"shield_before_net", 40, 60, 40, 40, 20},
	} {
		for _, healFirst := range []bool{false, true} {
			t.Run(tc.name+map[bool]string{true: "_heal_first", false: "_hit_first"}[healFirst], func(t *testing.T) {
				w := makeSkillWorld(t)
				v, h, a := &w.units[1], &w.units[0], &w.units[5]
				// Give casters the canonical relative IDs, then resolve in that order.
				oldH, oldA := h.ID, a.ID
				h.ID, a.ID = "b-heal", "a-hit"
				if healFirst {
					h.ID, a.ID = "a-heal", "b-hit"
				}
				w.byID[h.ID], w.byID[a.ID] = h, a
				w.actors[h.ID], w.actors[a.ID] = w.actors[oldH], w.actors[oldA]
				v.Stats.HP, v.hp, v.Stats.Defense = 100, tc.start, 0
				a.Stats.Attack, h.Stats.Attack = tc.attack, tc.mend
				a.pos, v.pos = Position{5, 3}, Position{6, 3}
				a.pending, a.release = v, 10
				hs := w.actors[h.ID]
				hs.signature = Signature{ID: "mend", Effect: "heal", AttackBps: 10000}
				hs.pending, hs.release = []*combatant{v}, 10
				turns := []*combatant{a, h}
				if healFirst {
					turns = []*combatant{h, a}
				}
				var events []EventV2
				for _, u := range turns {
					events = append(events, w.Step(Turn{Tick: 10, Phase: Resolve, Fighter: u.Fighter}, nil)...)
				}
				// Guard resolves after both HP intents, but before their
				// application, independently of the caster-ID ordering.
				if tc.shield > 0 {
					events = append(events, w.applyEffect(h, v, "brace", "shield", tc.shield, 20)...)
				}
				if v.hp != tc.start {
					t.Fatalf("HP mutated before all due actions: %d", v.hp)
				}
				events = append(events, w.Step(Turn{Tick: 10, Phase: Defeats, Fighter: v.Fighter}, nil)...)
				if v.hp != tc.want || v.defeated != (tc.want == 0) {
					t.Fatalf("HP=%d KO=%v, expected %d", v.hp, v.defeated, tc.want)
				}
				projected := tc.start
				for _, e := range events {
					if e.Target != v.ID {
						continue
					}
					switch e.Kind {
					case "damage":
						projected -= e.Amount
					case "heal":
						if projected == 0 {
							t.Fatal("visible revive")
						}
						projected += e.Amount
					}
					if projected < 0 || projected > 100 {
						t.Fatal("impossible projection")
					}
				}
				if projected != tc.want {
					t.Fatal("replay", projected, tc.want)
				}
				if tc.shield > 0 && w.actors[v.ID].shield != nil {
					t.Fatal("unconsumed shield")
				}
				if tc.want == 0 {
					hs.pending, hs.release = []*combatant{v}, 11
					w.Step(Turn{Tick: 11, Phase: Resolve, Fighter: h.Fighter}, nil)
					if e := w.Step(Turn{Tick: 11, Phase: Defeats, Fighter: v.Fighter}, nil); len(e) > 0 || v.hp != 0 {
						t.Fatal("later resurrection")
					}
				}
			})
		}
	}
}
