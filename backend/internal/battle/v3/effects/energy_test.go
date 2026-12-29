package effects

import (
	"reflect"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

func energyActor(r TickResult, id string) []EnergyDelta {
	var out []EnergyDelta
	for _, e := range r.Energy {
		if e.ActorID == id {
			out = append(out, e)
		}
	}
	return out
}
func directEnergy(source, target, skill string, points int64, ordinal uint32) DirectAction {
	return DirectAction{SourceID: source, TargetID: target, SkillID: skill, Ordinal: ordinal, Effect: Definition{ID: skill, Op: Energy, Points: points}}
}
func TestIntrinsicEnergyPhasesCappedRegenCostAndSettlement(t *testing.T) {
	r := map[string]School{"owner": Kiln, "ally": Tide, "enemy": Fold}
	e := Definition{ID: "ward", Op: Shield, Selector: Selector{Which: Self}, Mode: damage.StrongestSingleHit, Points: 1, Ticks: 1, SourceDeath: Persist}
	c := compiled(t, nil, []Definition{e}, []Binding{{ID: "ward-at-start", Owner: "owner", When: BattleStart, Effect: e.ID}}, r)
	for _, initial := range []int64{96, 97} {
		a, b, d := cActor(c, "a", "owner", damage.Attacker, 1, 1000, 100), cActor(c, "b", "ally", damage.Attacker, 2, 1000, 100), cActor(c, "d", "enemy", damage.Defender, 1, 1000, 1)
		a.Energy = initial
		s := battle(t, c, a, b, d)
		for s.NextTick() < 20 {
			s, _ = step(t, s, Declarations{})
		}
		f := begin(t, s)
		if f.actors[a.ID].Energy != 100 || s.actors[a.ID].Energy != initial {
			t.Fatal("regen not capped in detached declaration view")
		}
		start := SignatureStart{ActorID: a.ID, SkillID: "signature", Ordinal: 1, ReleaseTick: 25}
		in := Declarations{SignatureStarts: []SignatureStart{start, start}}
		next, out, err := f.Resolve(in)
		if err == nil || next != nil || !reflect.DeepEqual(out, TickResult{}) {
			t.Fatal("duplicate cost accepted")
		}
		in = Declarations{SignatureStarts: []SignatureStart{start}, Direct: []DirectAction{directEnergy("b", "a", "supply", 27, 1), directEnergy("d", "a", "drain", -25, 1), basic("d", "a", 2)}}
		next, out, err = f.Resolve(in)
		if err != nil {
			t.Fatal(err)
		}
		deltas := energyActor(out, "a")
		if len(deltas) != 3 || deltas[0].Stage != BoundaryEnergy || deltas[0].Before != initial || deltas[0].After != 100 ||
			deltas[1].Stage != DeclarationEnergy || deltas[1].Before != 100 || deltas[1].After != 0 || deltas[1].Intrinsic[0].Kind != SignatureCost ||
			deltas[2].Stage != SettlementEnergy || deltas[2].Before != 0 || deltas[2].After != 6 || next.actors["a"].Energy != 6 {
			t.Fatalf("energy phase mismatch: %+v", deltas)
		}
		if len(deltas[2].Contributions) != 2 || len(deltas[2].Intrinsic) != 1 || deltas[2].Intrinsic[0].Kind != LossGain {
			t.Fatal("authored energy and actual net loss not distinctly settled")
		}
	}
}
func TestBasicGainShieldAbsorptionHealCancellationAndSameTickKO(t *testing.T) {
	r := map[string]School{"source": Kiln, "target": Fold, "ally": Fold, "spare": Kiln}
	sh := Definition{ID: "ward", Op: Shield, Selector: Selector{Which: Self}, Mode: damage.StrongestSingleHit, Points: 100, Ticks: 5, SourceDeath: Persist}
	c := compiled(t, nil, []Definition{sh}, []Binding{{ID: "ward-start", Owner: "target", When: BattleStart, Effect: sh.ID}}, r)
	a, d, b, spare := cActor(c, "a", "source", damage.Attacker, 1, 10, 10), cActor(c, "d", "target", damage.Defender, 1, 1000, 100), cActor(c, "b", "ally", damage.Defender, 2, 1000, 10), cActor(c, "spare", "spare", damage.Attacker, 2, 1000, 10)
	s := battle(t, c, a, d, b, spare)
	// First basic is fully absorbed; its living source is simultaneously
	// defeated by the other landed basic. Both actors earn valid-basic gain,
	// neither gets survivor net HP-loss gain.
	s, r0 := step(t, s, Declarations{Direct: []DirectAction{basic("a", "d", 1), basic("d", "a", 1)}})
	if s.actors["a"].HP != 0 || s.actors["a"].Energy != 10 || s.actors["d"].HP != 1000 || s.actors["d"].Energy != 10 {
		t.Fatal("valid basic/KO/shield intrinsic gain mismatch")
	}
	for _, id := range []string{"a", "d"} {
		got := energyActor(r0, id)
		if len(got) != 1 || len(got[0].Intrinsic) != 1 || got[0].Intrinsic[0].Kind != BasicGain {
			t.Fatal("incorrect intrinsic contribution")
		}
	}
	// Second hit is offset by same-tick heal; target must not gain +4.
	heal := DirectAction{SourceID: "b", TargetID: "d", SkillID: "heal", Ordinal: 1, Effect: Definition{ID: "test-heal", Op: Heal, CoefficientBPS: 10000}}
	s, r1 := step(t, s, Declarations{Direct: []DirectAction{basic("spare", "d", 1), heal}})
	if s.actors["d"].HP != 1000 || s.actors["d"].Energy != 10 || len(energyActor(r1, "d")) != 0 || s.actors["spare"].Energy != 10 {
		t.Fatal("heal-offset hit gained incorrect HP-loss energy")
	}
}
func TestPlanRetainsTargetsAndRejectsWrongRelease(t *testing.T) {
	r := map[string]School{"owner": Kiln, "ally": Tide, "enemy": Fold, "other": Vault}
	e := Definition{ID: "healing", Op: Heal, Selector: Selector{Which: WoundedAlly}, CoefficientBPS: 10000}
	c := compiled(t, nil, []Definition{e}, []Binding{{ID: "secondary-heal", Owner: "owner", When: Secondary, Effect: e.ID}}, r)
	a, b, d, o := cActor(c, "a", "owner", damage.Attacker, 1, 1000, 100), cActor(c, "b", "ally", damage.Attacker, 2, 100, 10), cActor(c, "d", "enemy", damage.Defender, 1, 1000, 100), cActor(c, "o", "other", damage.Attacker, 3, 1000, 10)
	b.HP = 1
	o.HP = 500
	s := battle(t, c, a, b, d, o)
	f := begin(t, s)
	plan, err := f.PlanSkill("a", "heal-secondary", Secondary, 1, 2, "")
	if err != nil {
		t.Fatal(err)
	}
	targets := plan.TargetIDs()
	if !reflect.DeepEqual(targets, []string{"b"}) {
		t.Fatal("wrong initial target")
	}
	targets[0] = "o" // external copy cannot reassign private plan
	s, _, err = f.Resolve(Declarations{TargetPlans: []SkillTargetPlan{plan}, Direct: []DirectAction{basic("d", "b", 1)}})
	if err != nil {
		t.Fatal(err)
	}
	s, _ = step(t, s, Declarations{})
	f = begin(t, s)
	release := SkillRelease{ActorID: "a", SkillID: "heal-secondary", When: Secondary, Ordinal: 1, Plan: plan}
	bad := release
	bad.Ordinal = 2
	if next, _, err := f.Resolve(Declarations{Releases: []SkillRelease{bad}}); err == nil || next != nil {
		t.Fatal("incorrect plan provenance accepted")
	}
	next, out, err := f.Resolve(Declarations{Releases: []SkillRelease{release}})
	if err != nil || len(out.Damage.Heals) != 0 || next.actors["o"].HP != 500 {
		t.Fatal("dead planned target silently reassigned")
	}
	foreign := battle(t, c, a, b, d, o)
	foreign, _ = step(t, foreign, Declarations{})
	foreign, _ = step(t, foreign, Declarations{})
	if n, _, err := begin(t, foreign).Resolve(Declarations{Releases: []SkillRelease{release}}); err == nil || n != nil {
		t.Fatal("foreign battle target plan accepted")
	}
}
