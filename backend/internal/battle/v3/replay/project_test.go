package replay

import (
	"fmt"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"testing"
)

func TestSemanticKeysDistinct(t *testing.T) {
	root := damage.RootAction{Owner: damage.Slot{Side: damage.Attacker, Number: 1}, Kind: damage.Cast, Tick: 4, SkillID: "basic", Ordinal: 1}
	clone := root
	if RootID(root) != RootID(clone) {
		t.Fatal("equal root unstable")
	}
	clone.Owner.Side = damage.Defender
	if RootID(root) == RootID(clone) || CastID("a.iven", "basic", 1) == CastID("a.iven", "basic", 2) {
		t.Fatal("distinct source identity collided")
	}
	if len(fmt.Sprint(RootID(root))) != 64 {
		t.Fatal("wrong hash format")
	}
}
