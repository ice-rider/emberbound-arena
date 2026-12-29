package effects

import (
	"cmp"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

// Actor has server-resolved attributes. HP/energy are the only attributes
// mutated by this lifecycle; position/movement remains part of engine #131.
type Actor struct {
	damage.Fighter
	HeroID string
	School School
	Energy int64
}

func relation(from, to damage.Side) damage.Relation {
	if from == to {
		return damage.Ally
	}
	return damage.Enemy
}

func actorOrder(a, b Actor) int {
	return cmp.Or(cmp.Compare(a.Slot.Side, b.Slot.Side), cmp.Compare(a.Slot.Number, b.Slot.Number))
}

func orderedActors(byID map[string]Actor) []Actor {
	out := make([]Actor, 0, len(byID))
	for _, a := range byID {
		out = append(out, a)
	}
	slices.SortFunc(out, actorOrder)
	return out
}

// selectTargets is deliberately slot-based and side-relative. No fallback
// from a dead locked enemy and no hidden randomness or string prefix ranking.
func selectTargets(actors map[string]Actor, owner Actor, selector Selector, lockedID string) []Actor {
	var out []Actor
	for _, a := range actors {
		if a.HP == 0 || selector.School != "" && a.School != selector.School {
			continue
		}
		ally := a.Slot.Side == owner.Slot.Side
		front := a.Slot.Number <= 2
		ok := false
		switch selector.Which {
		case Self:
			ok = a.ID == owner.ID
		case LockedEnemy:
			ok = !ally && a.ID == lockedID
		case AllAllies:
			ok = ally
		case AllEnemies:
			ok = !ally
		case AllyFront:
			ok = ally && front
		case AllyRear:
			ok = ally && !front
		case EnemyFront:
			ok = !ally && front
		case EnemyRear:
			ok = !ally && !front
		case WoundedAlly:
			ok = ally && a.HP < a.MaxHP
		}
		if ok {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(a, b Actor) int {
		if selector.Which == WoundedAlly {
			// Cross multiplication is bounded by 1e12.
			if c := cmp.Compare(a.HP*b.MaxHP, b.HP*a.MaxHP); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.Slot.Number, b.Slot.Number)
	})
	if selector.Which == WoundedAlly && len(out) > 1 {
		return out[:1]
	}
	return out
}
