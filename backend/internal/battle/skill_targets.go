package battle

import "slices"

// Compare integer HP ratios, not rounded percentages. Rank using immutable
// formation lanes for signatures; basic attacks still use the pathfinder.
func healthRank(a, b *combatant) int {
	lhs, rhs := int64(a.hp)*int64(b.Stats.HP), int64(b.hp)*int64(a.Stats.HP)
	switch {
	case lhs < rhs:
		return -1
	case lhs > rhs:
		return 1
	default:
		return 0
	}
}
func rearLane(slot uint8) int { return [...]int{0, 3, 5, 3, 4, 5}[slot] }

func (w *skillWorld) targets(u *combatant) []*combatant {
	rule := w.actors[u.ID].signature.Target
	var pool []*combatant
	for i := range w.units {
		v := &w.units[i]
		if v.hp <= 0 {
			continue
		}
		ally := u.Side == v.Side
		switch rule {
		case "front-ally", "own-front-row":
			if !ally || v.Slot > 2 {
				continue
			}
		case "single-ally-rear":
			if !ally || v.Slot <= 2 {
				continue
			}
		case "wounded-ally":
			if !ally {
				continue
			}
		case "ready-ally":
			if !ally || u == v || w.actors[v.ID].energy == energyCap {
				continue
			}
		case "enemy-front-row":
			if ally || v.Slot > 2 {
				continue
			}
		default:
			if ally {
				continue
			}
		}
		pool = append(pool, v)
	}
	if len(pool) == 0 {
		return nil
	}
	slices.SortFunc(pool, func(a, b *combatant) int {
		switch rule {
		case "front-ally", "wounded-ally", "weak-enemy":
			if c := healthRank(a, b); c != 0 {
				return c
			}
		case "ready-ally":
			if d := w.actors[b.ID].energy - w.actors[a.ID].energy; d != 0 {
				return d
			}
		case "opposite-rear", "single-ally-rear", "enemy-front":
			rear := rule != "enemy-front"
			aGood, bGood := (a.Slot > 2) == rear, (b.Slot > 2) == rear
			if aGood != bGood {
				if aGood {
					return -1
				}
				return 1
			}
			if d := absolute(rearLane(u.Slot)-rearLane(a.Slot)) - absolute(rearLane(u.Slot)-rearLane(b.Slot)); d != 0 {
				return d
			}
		}
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	if rule == "enemy-front-row" || rule == "own-front-row" {
		return pool
	}
	return pool[:1]
}
