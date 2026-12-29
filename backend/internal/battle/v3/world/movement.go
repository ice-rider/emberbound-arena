package world

import (
	"cmp"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

func origin(s damage.Slot) Position {
	x := 0
	if s.Number <= 2 {
		x = 2
	}
	if s.Side == damage.Defender {
		x = FieldWidth - 1 - x
	}
	return Position{x, [...]int{0, 2, 4, 1, 3, 5}[s.Number]}
}
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func distance(a, b Position) int { return max(abs(a.X-b.X), abs(a.Y-b.Y)) }
func reach(band uint8) int       { return [...]int{0, 1, 6, 10}[band] }
func inside(p Position) bool     { return p.X >= 0 && p.X < FieldWidth && p.Y >= 0 && p.Y < FieldHeight }

type occupied [FieldWidth][FieldHeight]bool

func occupation(v []FighterView) occupied {
	var out occupied
	for _, u := range v {
		if u.Actor.HP > 0 {
			out[u.Position.X][u.Position.Y] = true
		}
	}
	return out
}
func nextStep(u, target FighterView, blocked occupied) (Position, bool) {
	type node struct{ at, first Position }
	var queue [FieldWidth * FieldHeight]node
	queue[0] = node{u.Position, u.Position}
	turn := 1
	if u.Actor.Slot.Side == damage.Defender {
		turn = -1
	}
	vert := 1
	if target.Position.Y < u.Position.Y || target.Position.Y == u.Position.Y && u.Actor.Slot.Number%2 == 0 {
		vert = -1
	}
	dirs := [...]Position{{turn, 0}, {turn, vert}, {turn, -vert}, {0, vert}, {0, -vert}, {-turn, vert}, {-turn, -vert}, {-turn, 0}}
	for head, tail := 0, 1; head < tail; head++ {
		cur := queue[head]
		for _, d := range dirs {
			p := Position{cur.at.X + d.X, cur.at.Y + d.Y}
			if !inside(p) || blocked[p.X][p.Y] {
				continue
			}
			blocked[p.X][p.Y] = true
			first := cur.first
			if head == 0 {
				first = p
			}
			if distance(p, target.Position) <= reach(u.RangeBands) {
				return first, true
			}
			queue[tail] = node{p, first}
			tail++
		}
	}
	return u.Position, false
}
func lane(slot uint8) uint8 {
	switch slot {
	case 1, 3:
		return 1
	case 2, 5:
		return 2
	default:
		return 0
	}
}
func opposite(a, b uint8) bool { return lane(a) == 0 || lane(a) == lane(b) }
func edgeIntact(u FighterView, views []FighterView) bool {
	for _, v := range views {
		if v.Actor.HP > 0 && v.Actor.Slot.Side != u.Actor.Slot.Side && v.Actor.Slot.Number <= 2 && opposite(u.Actor.Slot.Number, v.Actor.Slot.Number) {
			return true
		}
	}
	return false
}
func sector(u, v FighterView, intact bool) int {
	own := opposite(u.Actor.Slot.Number, v.Actor.Slot.Number)
	if v.Actor.Slot.Number <= 2 {
		if own {
			return 1
		}
		if u.RangeBands >= 2 {
			return 2
		}
		return 0
	}
	if u.RangeBands == 3 && !intact && lane(u.Actor.Slot.Number) == lane(v.Actor.Slot.Number) {
		return 1
	}
	return 0
}
func compareNear(u, a, b FighterView) int {
	return cmp.Or(cmp.Compare(distance(u.Position, a.Position), distance(u.Position, b.Position)), cmp.Compare(a.Actor.Slot.Number, b.Actor.Slot.Number))
}
func comparePreferred(u, a, b FighterView) int {
	if u.Role == "finisher" {
		if c := cmp.Compare(a.Actor.HP*b.Actor.MaxHP, b.Actor.HP*a.Actor.MaxHP); c != 0 {
			return c
		}
	}
	return compareNear(u, a, b)
}

type targetChoice struct {
	index     int
	step      Position
	needsMove bool
}

func chooseTarget(u FighterView, views []FighterView, blocked occupied, requirePath bool) targetChoice {
	best, fallback := targetChoice{index: -1}, targetChoice{index: -1}
	bestRank := 0
	intact := edgeIntact(u, views)
	for i, v := range views {
		if v.Actor.HP == 0 || v.Actor.Slot.Side == u.Actor.Slot.Side {
			continue
		}
		c := targetChoice{index: i}
		if requirePath && distance(u.Position, v.Position) > reach(u.RangeBands) {
			p, ok := nextStep(u, v, blocked)
			if !ok {
				continue
			}
			c.step, c.needsMove = p, true
		}
		if fallback.index < 0 || compareNear(u, v, views[fallback.index]) < 0 {
			fallback = c
		}
		r := sector(u, v, intact)
		if r != 0 && (best.index < 0 || r < bestRank || r == bestRank && comparePreferred(u, v, views[best.index]) < 0) {
			best, bestRank = c, r
		}
	}
	if best.index >= 0 {
		return best
	}
	return fallback
}

type moveProposal struct {
	index int
	to    Position
}

func compareMove(a, b FighterView) int {
	// No attacker/defender prefix or visitation ordering. Identical
	// slot/hero contenders stall; #131 remains the competitive fairness gate.
	return cmp.Or(cmp.Compare(a.Actor.Slot.Number, b.Actor.Slot.Number), cmp.Compare(a.Actor.HeroID, b.Actor.HeroID))
}

// winners were all proposed from the same initially occupied snapshot.
// Contested destination: side-neutral slot/hero priority, exact tie denied.
func moveWinners(proposals []moveProposal, views []FighterView) map[int]Position {
	type contender struct {
		index int
		tied  bool
	}
	cells := make(map[Position]contender)
	for _, p := range proposals {
		c, ok := cells[p.to]
		if !ok {
			cells[p.to] = contender{index: p.index}
			continue
		}
		rank := compareMove(views[p.index], views[c.index])
		if rank < 0 {
			cells[p.to] = contender{index: p.index}
		} else if rank == 0 {
			c.tied = true
			cells[p.to] = c
		}
	}
	out := make(map[int]Position)
	for pos, c := range cells {
		if !c.tied {
			out[c.index] = pos
		}
	}
	return out
}
