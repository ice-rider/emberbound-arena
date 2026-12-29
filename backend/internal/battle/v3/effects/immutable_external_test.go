package effects_test

import (
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
	"reflect"
	"testing"
)

const aliasCatalogue = `{"catalogVersion":"effects.v1","rulesVersion":"classic-effects-v3","replayVersion":"battle.v3","rosterVersion":"roster.v1-shoal.v1-wave2.v1","groups":[],"effects":[{"id":"pulse","op":"dot","selector":{"which":"all-enemies"},"priority":50,"channel":"physical","coefficientBps":10000,"period":1,"ticks":3,"sourceDeath":"persist","dispellable":true}],"bindings":[{"id":"pulse-on","owner":"caster","when":"signature","effect":"pulse"}]}`

func aliasFrame(t *testing.T) *effects.Frame {
	t.Helper()
	c, err := effects.LoadCatalog([]byte(aliasCatalogue), map[string]effects.School{"caster": effects.Kiln, "enemy": effects.Fold})
	if err != nil {
		t.Fatal(err)
	}
	a := func(id, hero string, school effects.School, side damage.Side, slot uint8) effects.Actor {
		return effects.Actor{Fighter: damage.Fighter{ID: id, Slot: damage.Slot{Side: side, Number: slot}, Attack: 100, HP: 1000, MaxHP: 1000}, HeroID: hero, School: school}
	}
	s, err := effects.NewState(c, []effects.Actor{a("caster", "caster", effects.Kiln, damage.Attacker, 1), a("enemy-one", "enemy", effects.Fold, damage.Defender, 1), a("enemy-two", "enemy", effects.Fold, damage.Defender, 2)})
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.BeginTick()
	if err != nil {
		t.Fatal(err)
	}
	next, _, err := f.Resolve(effects.Declarations{Releases: []effects.SkillRelease{{ActorID: "caster", SkillID: "pulse-cast", When: effects.Signature, Ordinal: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	f, err = next.BeginTick()
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func TestPublicFrozenStatusAndEventViewsCannotCorruptFork(t *testing.T) {
	f := aliasFrame(t)
	next, report, err := f.Resolve(effects.Declarations{})
	if err != nil {
		t.Fatal(err)
	}
	pristine, _, err := f.Resolve(effects.Declarations{})
	if err != nil {
		t.Fatal(err)
	}
	view := f.ActiveStatuses()
	if len(view) != 2 || len(report.StatusEvents) != 2 {
		t.Fatal("expected two frozen status applications")
	}
	// This exact exported pointer allowed the old external package to assign
	// another whole FrozenOffense through it. Accessibility is part of the API
	// invariant, not a promise that callers refrain from pointer writes.
	if field, ok := reflect.TypeOf(view[0]).FieldByName("Frozen"); ok && field.IsExported() {
		t.Fatal("frozen proof pointer escapes")
	}
	view[0] = view[1]
	view[0].Origin.TargetID = "corrupted"
	report.StatusEvents[0].Status = report.StatusEvents[1].Status
	activeView := next.ActiveStatuses()
	activeView[0] = activeView[1]
	evView := next.EligibleStatuses()
	evView[0] = evView[1]
	for _, s := range []*effects.State{next, pristine} {
		due, err := s.BeginTick()
		if err != nil {
			t.Fatal(err)
		}
		_, r, err := due.Resolve(effects.Declarations{})
		if err != nil {
			t.Fatalf("public view corrupted periodic fork: %v", err)
		}
		if len(r.Damage.Hits) != 2 {
			t.Fatal("periodic hit lost")
		}
		targets := map[string]bool{}
		for _, h := range r.Damage.Hits {
			targets[h.TargetID] = true
			if h.Unshielded != 100 || h.FrozenApplication == nil {
				t.Fatal("wrong frozen damage/provenance")
			}
		}
		if !targets["enemy-one"] || !targets["enemy-two"] {
			t.Fatal("DoT target changed")
		}
	}
}
