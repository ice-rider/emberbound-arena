package world

import (
	"reflect"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
)

func candidate(id string, side damage.Side, slot uint8, hp, max, energy int64) effects.Actor {
	return effects.Actor{Fighter: damage.Fighter{ID: id, Slot: damage.Slot{Side: side, Number: slot}, HP: hp, MaxHP: max}, Energy: energy}
}
func TestLegacyTargetClassesAndFrozenCompatibility(t *testing.T) {
	owner := candidate("self", damage.Attacker, 3, 100, 100, 99)
	a1 := candidate("a1", damage.Attacker, 1, 70, 100, 90)
	a2 := candidate("a2", damage.Attacker, 2, 50, 100, 90)
	a4 := candidate("a4", damage.Attacker, 4, 100, 100, 100)
	d1 := candidate("d1", damage.Defender, 1, 41, 100, 0)
	d2 := candidate("d2", damage.Defender, 2, 20, 51, 0)
	d3 := candidate("d3", damage.Defender, 3, 30, 60, 0)
	d5 := candidate("d5", damage.Defender, 5, 100, 100, 0)
	for _, v := range []struct {
		rule   string
		owner  effects.Actor
		others []effects.Actor
		want   []string
	}{
		{"front-ally", owner, []effects.Actor{a1, a2, owner, d1}, []string{"a2"}},
		{"wounded-ally", owner, []effects.Actor{candidate("a2", damage.Attacker, 2, 100, 100, 0), candidate("a1", damage.Attacker, 1, 100, 100, 0), owner}, []string{"a1"}},
		{"single-ally-rear", a1, []effects.Actor{a1, a2}, nil},
		{"single-ally-rear", a1, []effects.Actor{a1, owner, a4}, []string{"self"}},
		{"opposite-rear", a1, []effects.Actor{d1, d2, d3, d5}, []string{"d3"}},
		{"opposite-rear", a1, []effects.Actor{d1, d2}, []string{"d1"}},
		{"enemy-front", a2, []effects.Actor{d5, d1, d2}, []string{"d2"}},
		{"enemy-front", a2, []effects.Actor{d3, d5}, []string{"d5"}},
		{"enemy-front-row", owner, []effects.Actor{d2, d1, d5}, []string{"d1", "d2"}},
		{"own-front-row", owner, []effects.Actor{a2, a1, owner}, []string{"a1", "a2"}},
		{"weak-enemy", a1, []effects.Actor{d1, d2, d3}, []string{"d2"}},
		{"ready-ally", owner, []effects.Actor{owner, a2, a1, a4, d1}, []string{"a1"}},
	} {
		if got := legacyTargets(v.owner, v.others, v.rule); !reflect.DeepEqual(got, v.want) {
			t.Fatalf("%s got %v want %v", v.rule, got, v.want)
		}
	}
}
