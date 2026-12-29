package effects_test

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
)

func planCatalog(t *testing.T, coefficient int64, when effects.Trigger) *effects.Catalog {
	t.Helper()
	raw := fmt.Sprintf(`{"catalogVersion":"effects.v1","rulesVersion":"classic-effects-v3","replayVersion":"battle.v3","rosterVersion":"roster.v1-shoal.v1-wave2.v1","groups":[],"effects":[{"id":"row","op":"damage","selector":{"which":"enemy-front"},"priority":50,"channel":"physical","coefficientBps":%d}],"bindings":[{"id":"row-binding","owner":"caster","when":"%s","effect":"row"}]}`, coefficient, when)
	c, err := effects.LoadCatalog([]byte(raw), map[string]effects.School{"caster": effects.Kiln, "enemy": effects.Fold})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func planState(t *testing.T, c *effects.Catalog, energy int64) *effects.State {
	t.Helper()
	s, err := effects.NewState(c, []effects.Actor{
		{Fighter: damage.Fighter{ID: "caster", Slot: damage.Slot{Side: damage.Attacker, Number: 1}, Attack: 100, HP: 1000, MaxHP: 1000}, HeroID: "caster", School: effects.Kiln, Energy: energy},
		{Fighter: damage.Fighter{ID: "enemy-one", Slot: damage.Slot{Side: damage.Defender, Number: 1}, Attack: 100, HP: 50, MaxHP: 50}, HeroID: "enemy", School: effects.Fold},
		{Fighter: damage.Fighter{ID: "enemy-two", Slot: damage.Slot{Side: damage.Defender, Number: 2}, Attack: 100, HP: 1000, MaxHP: 1000}, HeroID: "enemy", School: effects.Fold},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func publicFrame(t *testing.T, s *effects.State) *effects.Frame {
	t.Helper()
	f, err := s.BeginTick()
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func publicResolve(t *testing.T, f *effects.Frame, d effects.Declarations) (*effects.State, effects.TickResult) {
	t.Helper()
	s, r, err := f.Resolve(d)
	if err != nil {
		t.Fatal(err)
	}
	return s, r
}
func publicReject(t *testing.T, f *effects.Frame, d effects.Declarations, name string) {
	t.Helper()
	if s, r, err := f.Resolve(d); err == nil || s != nil || !reflect.DeepEqual(r, effects.TickResult{}) {
		t.Fatalf("%s accepted or returned partial result", name)
	}
}
func rowPlan(t *testing.T, f *effects.Frame, when effects.Trigger, due uint32) effects.SkillTargetPlan {
	t.Helper()
	p, err := f.PlanSkill("caster", "row-cast", when, 1, due, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func rowRelease(p effects.SkillTargetPlan, when effects.Trigger) effects.Declarations {
	return effects.Declarations{Releases: []effects.SkillRelease{{Plan: p, ActorID: "caster", SkillID: "row-cast", When: when, Ordinal: 1}}}
}
func rowTargets(t *testing.T, r effects.TickResult, coefficient int64, want []string) {
	t.Helper()
	var targets []string
	for _, h := range r.Damage.Hits {
		targets = append(targets, h.TargetID)
		if h.Unshielded != coefficient || h.EffectID != "row" {
			t.Fatalf("unexpected row damage: %+v", h)
		}
	}
	if !reflect.DeepEqual(targets, want) {
		t.Fatalf("row targets %v != %v", targets, want)
	}
}
func TestPublicCatalogReplacementCannotRewriteExistingBattle(t *testing.T) {
	c := planCatalog(t, 10000, effects.Secondary)
	s := planState(t, c, 0)
	// Establish a real first tick, then schedule a declaration before an
	// externally legal whole-value replacement of the source catalogue.
	s, _ = publicResolve(t, publicFrame(t, s), effects.Declarations{})
	f := publicFrame(t, s)
	p := rowPlan(t, f, effects.Secondary, 2)
	metadata := c.TriggeredDefinitions("caster", effects.Secondary)
	metadata[0].CoefficientBPS = 40000
	branch, _ := publicResolve(t, f, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{p}})
	wantTargets := []string{"enemy-one", "enemy-two"}
	*c = *planCatalog(t, 20000, effects.Secondary)
	_, got := publicResolve(t, publicFrame(t, branch), rowRelease(p, effects.Secondary))
	rowTargets(t, got, 100, wantTargets)
	// A new battle deliberately using the replacement gets the new data,
	// proving this is a real changed catalogue, not an ineffectual assignment.
	other := planState(t, c, 0)
	otherFrame := publicFrame(t, other)
	nextPlan := rowPlan(t, otherFrame, effects.Secondary, 1)
	other, _ = publicResolve(t, otherFrame, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{nextPlan}})
	_, got = publicResolve(t, publicFrame(t, other), rowRelease(nextPlan, effects.Secondary))
	rowTargets(t, got, 200, wantTargets)
}
func TestPublicTargetPlansAreBoundToAcceptedBranchHistory(t *testing.T) {
	c := planCatalog(t, 10000, effects.Secondary)
	f := publicFrame(t, planState(t, c, 0))
	kill := effects.DirectAction{SourceID: "caster", TargetID: "enemy-one", SkillID: "basic", Ordinal: 1,
		Effect: effects.Definition{ID: "basic", Op: effects.Damage, Channel: damage.Physical, CoefficientBPS: damage.Basis}}
	a, _ := publicResolve(t, f, effects.Declarations{Direct: []effects.DirectAction{kill}})
	b, _ := publicResolve(t, f, effects.Declarations{})
	fa, fb := publicFrame(t, a), publicFrame(t, b)
	pa, pb := rowPlan(t, fa, effects.Secondary, 2), rowPlan(t, fb, effects.Secondary, 2)
	if !reflect.DeepEqual(pa.TargetIDs(), []string{"enemy-two"}) || !reflect.DeepEqual(pb.TargetIDs(), []string{"enemy-one", "enemy-two"}) {
		t.Fatal("branches did not genuinely diverge")
	}
	publicReject(t, fb, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{pa}}, "cross-frame registration")
	publicReject(t, fb, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{pb, pb}}, "duplicate registration")
	publicReject(t, fb, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{pb}, Releases: rowRelease(effects.SkillTargetPlan{}, effects.Secondary).Releases}, "same-tick immediate release bypass")
	na, _ := publicResolve(t, fa, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{pa}})
	nb, _ := publicResolve(t, fb, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{pb}})
	noPlan, _ := publicResolve(t, fb, effects.Declarations{})
	fa, fb = publicFrame(t, na), publicFrame(t, nb)
	publicReject(t, fb, rowRelease(pa, effects.Secondary), "wrong branch release")
	publicReject(t, publicFrame(t, noPlan), rowRelease(pb, effects.Secondary), "never accepted plan")
	publicReject(t, fb, rowRelease(effects.SkillTargetPlan{}, effects.Secondary), "zero-plan bypass")
	publicReject(t, fb, effects.Declarations{}, "missing valid due release")
	_, ra := publicResolve(t, fa, rowRelease(pa, effects.Secondary))
	rowTargets(t, ra, 100, []string{"enemy-two"})
	afterB, rb := publicResolve(t, fb, rowRelease(pb, effects.Secondary))
	rowTargets(t, rb, 100, []string{"enemy-one", "enemy-two"})
	_, rbAgain := publicResolve(t, fb, rowRelease(pb, effects.Secondary))
	if !reflect.DeepEqual(rb, rbAgain) {
		t.Fatal("accepted immutable branch could not re-resolve")
	}
	publicReject(t, publicFrame(t, afterB), rowRelease(pb, effects.Secondary), "consumed plan reuse")
}
func TestPublicSignaturePlanRequiresMatchingPaidStart(t *testing.T) {
	f := publicFrame(t, planState(t, planCatalog(t, 10000, effects.Signature), 100))
	p := rowPlan(t, f, effects.Signature, 2)
	d := effects.Declarations{TargetPlans: []effects.SkillTargetPlan{p}}
	publicReject(t, f, d, "unpaid signature plan")
	d.SignatureStarts = []effects.SignatureStart{{ActorID: "caster", SkillID: "row-cast", Ordinal: 2, ReleaseTick: 2}}
	publicReject(t, f, d, "wrong ordinal cost")
	d.SignatureStarts[0].Ordinal = 1
	s, r := publicResolve(t, f, d)
	if len(r.Energy) != 1 || r.Energy[0].Stage != effects.DeclarationEnergy || r.Energy[0].After != 0 {
		t.Fatal("signature did not pay once")
	}
	mid := publicFrame(t, s)
	publicReject(t, mid, rowRelease(p, effects.Signature), "early release")
	publicReject(t, mid, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{rowPlan(t, mid, effects.Signature, 3)}}, "overlapping target plan")
	s, _ = publicResolve(t, mid, effects.Declarations{})
	_, done := publicResolve(t, publicFrame(t, s), rowRelease(p, effects.Signature))
	rowTargets(t, done, 100, []string{"enemy-one", "enemy-two"})
	for _, e := range done.Energy {
		if e.Stage == effects.DeclarationEnergy {
			t.Fatal("release charged signature again")
		}
	}
}
func TestPublicPreparedFrameSurvivesStateHandleReplacement(t *testing.T) {
	c := planCatalog(t, 10000, effects.Secondary)
	s := planState(t, c, 0)
	frame := publicFrame(t, s)
	p := rowPlan(t, frame, effects.Secondary, 1)
	other, _ := publicResolve(t, frame, effects.Declarations{})
	*s = *other
	next, result := publicResolve(t, frame, effects.Declarations{TargetPlans: []effects.SkillTargetPlan{p}})
	if result.Tick != 0 || next.NextTick() != 1 {
		t.Fatal("prepared frame's time rewrote after state handle replacement")
	}
	_, result = publicResolve(t, publicFrame(t, next), rowRelease(p, effects.Secondary))
	rowTargets(t, result, 100, []string{"enemy-one", "enemy-two"})
}
