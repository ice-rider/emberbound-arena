package battle

// Position addresses one of 13 x 7 combat cells. Slot is never changed by movement.
type Position struct {
	X int `json:"x"`
	Y int `json:"y"`
}

const (
	fieldWidth   = 13
	fieldHeight  = 7
	moveInterval = 4
)

func origin(f Fighter) Position {
	x := 0
	if f.Slot <= 2 {
		x = 2
	}
	if f.Side == Defender {
		x = fieldWidth - 1 - x
	}
	return Position{x, [...]int{0, 2, 4, 1, 3, 5}[f.Slot]}
}

func absolute(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func distance(a, b Position) int { return max(absolute(a.X-b.X), absolute(a.Y-b.Y)) }
func inside(p Position) bool     { return p.X >= 0 && p.X < fieldWidth && p.Y >= 0 && p.Y < fieldHeight }
func reach(band int) int         { return [...]int{0, 1, 6, 10}[band] }

// A short breadth-first walk finds the first unoccupied cell within reach.
// Neighbours are mirrored across sides. A blocked fighter waits rather than
// jumping through another fighter. Each search visits at most 91 cells.
func (w *combatWorld) nextStep(u, target *combatant) (Position, bool) {
	type node struct{ at, first Position }
	var visited [fieldWidth][fieldHeight]bool
	var queue [fieldWidth * fieldHeight]node
	for i := range w.units {
		other := &w.units[i]
		if other.hp > 0 {
			visited[other.pos.X][other.pos.Y] = true
		}
	}
	queue[0] = node{u.pos, u.pos}
	turn := 1
	if u.Side == Defender {
		turn = -1
	}
	vert := 1
	if target.pos.Y < u.pos.Y || (target.pos.Y == u.pos.Y && u.Slot%2 == 0) {
		vert = -1
	}
	dirs := [...]Position{{turn, 0}, {turn, vert}, {turn, -vert}, {0, vert}, {0, -vert}, {-turn, vert}, {-turn, -vert}, {-turn, 0}}
	for head, tail := 0, 1; head < tail; head++ {
		cur := queue[head]
		for _, d := range dirs {
			p := Position{cur.at.X + d.X, cur.at.Y + d.Y}
			if !inside(p) || visited[p.X][p.Y] {
				continue
			}
			visited[p.X][p.Y] = true
			first := cur.first
			if head == 0 {
				first = p
			}
			if distance(p, target.pos) <= reach(u.Stats.RangeBands) {
				return first, true
			}
			queue[tail] = node{p, first}
			tail++
		}
	}
	return u.pos, false
}
