package effects

import (
	"reflect"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

func TestSelectorSchoolBeforePriorityAndNoFallback(t *testing.T) {
	owner := actor("owner", "hero", Kiln, damage.Attacker, 1, 100, 100)
	a2 := actor("friend2", "hero", Fold, damage.Attacker, 2, 100, 100)
	a2.HP = 30
	a3 := actor("friend3", "hero", Kiln, damage.Attacker, 3, 1000, 100)
	a3.HP = 300
	d1 := actor("enemy1", "hero", Kiln, damage.Defender, 1, 100, 100)
	d2 := actor("enemy2", "hero", Fold, damage.Defender, 2, 100, 100)
	d2.HP = 0
	d3 := actor("enemy3", "hero", Tide, damage.Defender, 3, 100, 100)
	actors := map[string]Actor{owner.ID: owner, a2.ID: a2, a3.ID: a3, d1.ID: d1, d2.ID: d2, d3.ID: d3}
	for _, v := range []struct {
		s      Selector
		locked string
		want   []string
	}{
		{Selector{Which: Self}, "", []string{"owner"}},
		{Selector{Which: AllAllies}, "", []string{"owner", "friend2", "friend3"}},
		{Selector{Which: AllEnemies}, "", []string{"enemy1", "enemy3"}},
		{Selector{Which: AllyFront}, "", []string{"owner", "friend2"}},
		{Selector{Which: AllyRear}, "", []string{"friend3"}},
		{Selector{Which: EnemyFront}, "", []string{"enemy1"}},
		{Selector{Which: EnemyRear}, "", []string{"enemy3"}},
		{Selector{Which: WoundedAlly}, "", []string{"friend2"}},
		{Selector{Which: WoundedAlly, School: Kiln}, "", []string{"friend3"}},
		{Selector{Which: LockedEnemy}, "enemy3", []string{"enemy3"}},
		{Selector{Which: LockedEnemy}, "enemy2", nil},
		{Selector{Which: LockedEnemy, School: Fold}, "enemy1", nil},
		{Selector{Which: Self, School: Fold}, "", nil},
	} {
		var ids []string
		for _, a := range selectTargets(actors, owner, v.s, v.locked) {
			ids = append(ids, a.ID)
		}
		if !reflect.DeepEqual(ids, v.want) {
			t.Fatalf("%+v got %v want %v", v.s, ids, v.want)
		}
	}
}
