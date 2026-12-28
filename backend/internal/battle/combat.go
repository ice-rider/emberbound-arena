package battle

import "fmt"

// Stats are resolved server-side from an immutable loadout. B0.1 uses no
// critical, dodge or variance draws; the existing seed is still validated.
type Stats struct {
	HP            int `json:"hp"`
	Attack        int `json:"attack"`
	Defense       int `json:"defense"`
	Resistance    int `json:"resistance"`
	IntervalTicks int `json:"intervalTicks"`
	RangeBands    int `json:"rangeBands"`
}
type Loadout struct {
	Fighter
	HeroID string
	Role   string
	Stats  Stats
}
type EventKind string

const (
	Move   EventKind = "move"
	Cast   EventKind = "cast"
	Impact EventKind = "impact"
	KO     EventKind = "ko"
)

// CombatEvent is internal, not battle.v1/v2. From/To are the occupied cells on
// Move; BeforeHP/AfterHP describe a single actually applied non-zero Impact.
type CombatEvent struct {
	Kind     EventKind `json:"kind"`
	Actor    string    `json:"actor"`
	Target   string    `json:"target,omitempty"`
	From     Position  `json:"from"`
	To       Position  `json:"to"`
	Windup   uint32    `json:"windup,omitempty"`
	Recovery uint32    `json:"recovery,omitempty"`
	Amount   int       `json:"amount,omitempty"`
	BeforeHP int       `json:"beforeHp,omitempty"`
	AfterHP  int       `json:"afterHp"`
}

type CombatResult struct {
	Timeline[CombatEvent]
	Outcome string `json:"outcome"`
}
type combatant struct {
	Loadout
	pos                           Position
	hp                            int
	defeated                      bool
	nextAction, nextMove, release uint32
	pending                       *combatant
}
type combatWorld struct {
	units []combatant
	byID  map[string]*combatant
}

func allowedRole(role string) bool {
	switch role {
	case "anchor", "bulwark", "mender", "row-mender", "raider", "sweeper", "piercer", "disruptor", "finisher", "battery", "row-warden", "rear-mender", "line-breaker":
		return true
	}
	return false
}

// Simulate accepts exactly five legal slots on each side and never changes inputs.
func Simulate(in Request, refs Refs, loadouts []Loadout) (CombatResult, error) {
	w, snap, err := newCombatWorld(refs, loadouts)
	if err != nil {
		return CombatResult{}, err
	}
	t, err := Run(in, snap, w)
	if err != nil {
		return CombatResult{}, err
	}
	return CombatResult{Timeline: t, Outcome: w.outcome()}, nil
}

func newCombatWorld(refs Refs, loadouts []Loadout) (*combatWorld, Snapshot, error) {
	if len(loadouts) != 2*teamSize {
		return nil, Snapshot{}, fmt.Errorf("battle: expected ten resolved loadouts")
	}
	w := &combatWorld{units: make([]combatant, len(loadouts)), byID: make(map[string]*combatant, len(loadouts))}
	snap := Snapshot{Refs: refs, Fighters: make([]Fighter, len(loadouts))}
	for i, l := range loadouts {
		s := l.Stats
		if l.Slot < 1 || l.Slot > 5 || l.Side > Defender || !validID.MatchString(l.HeroID) || !allowedRole(l.Role) ||
			s.HP < 1 || s.HP > 1000000 || s.Attack < 1 || s.Attack > 1000000 || s.Defense < 0 || s.Defense > 1000000 || s.Resistance < 0 || s.Resistance > 1000000 ||
			s.IntervalTicks < 4 || s.IntervalTicks > 1800 || s.RangeBands < 1 || s.RangeBands > 3 {
			return nil, Snapshot{}, fmt.Errorf("battle: invalid resolved loadout %q", l.ID)
		}
		snap.Fighters[i] = l.Fighter
		w.units[i] = combatant{Loadout: l, pos: origin(l.Fighter), hp: s.HP}
		w.byID[l.ID] = &w.units[i]
	}
	return w, snap, nil
}

// Defense and coefficient are applied with a single truncation, using bounded
// int64 intermediates (even on 32-bit Go). Coefficient 10000 = one basic hit.
func hitAmount(attack, coefficient, defense int) int {
	return max(1, int(int64(attack)*int64(coefficient)/(100*int64(100+defense))))
}

// Basic intent is held through windup. A lost target or range invalidates the
// impact; it never silently transfers to a new target mid-swing. No chasing in recovery.
func (w *combatWorld) Step(t Turn, _ *Random) []CombatEvent {
	u := w.byID[t.Fighter.ID]
	if u.defeated {
		return nil
	}
	switch t.Phase {
	case Declare:
		if u.pending != nil || t.Tick < u.nextAction {
			return nil
		}
		target := w.choose(u)
		if target == nil {
			return nil
		}
		if distance(u.pos, target.pos) > reach(u.Stats.RangeBands) {
			if t.Tick < u.nextMove {
				return nil
			}
			u.nextMove = t.Tick + moveInterval
			pos, ok := w.nextStep(u, target)
			if !ok {
				return nil
			}
			from := u.pos
			u.pos = pos
			u.nextAction = t.Tick + moveInterval
			return []CombatEvent{{Kind: Move, Actor: u.ID, From: from, To: pos}}
		}
		length := uint32(u.Stats.IntervalTicks)
		windup := max(1, length/4)
		u.pending = target
		u.release = t.Tick + windup
		u.nextAction = t.Tick + length
		return []CombatEvent{{Kind: Cast, Actor: u.ID, Target: target.ID, Windup: windup, Recovery: length - windup}}
	case Resolve:
		if u.pending == nil || u.release != t.Tick {
			return nil
		}
		target := u.pending
		u.pending = nil
		if target.defeated || target.hp == 0 || distance(u.pos, target.pos) > reach(u.Stats.RangeBands) {
			return nil
		}
		amount := min(target.hp, hitAmount(u.Stats.Attack, 10000, target.Stats.Defense))
		before := target.hp
		target.hp -= amount
		return []CombatEvent{{Kind: Impact, Actor: u.ID, Target: target.ID, Amount: amount, BeforeHP: before, AfterHP: target.hp}}
	case Defeats:
		if u.hp == 0 {
			u.defeated = true
			u.pending = nil
			return []CombatEvent{{Kind: KO, Actor: u.ID}}
		}
	}
	return nil
}

// A tactical lane is determined by the immutable formation slot, not the
// moving unit's instantaneous cell. Center sees either front edge.
func formationLane(slot uint8) uint8 {
	switch slot {
	case 1, 3:
		return 1
	case 2, 5:
		return 2
	default:
		return 0
	}
}

func directlyOpposite(a, b uint8) bool {
	return formationLane(a) == 0 || formationLane(a) == formationLane(b)
}

func (w *combatWorld) edgeIntact(u *combatant) bool {
	for i := range w.units {
		v := &w.units[i]
		if v.Side != u.Side && v.hp > 0 && v.Slot <= 2 && directlyOpposite(u.Slot, v.Slot) {
			return true
		}
	}
	return false
}

// Sector rank zero is not a priority target. Band 3 can advance to its
// corresponding rear lane only after its own edge falls. The center must
// wait until both edges are gone, and then sees its center rear first.
func sector(u, v *combatant, edgeIntact bool) int {
	own := directlyOpposite(u.Slot, v.Slot)
	if v.Slot <= 2 {
		if own {
			return 1
		}
		if u.Stats.RangeBands >= 2 {
			return 2
		}
		return 0
	}
	if u.Stats.RangeBands == 3 && !edgeIntact && formationLane(u.Slot) == formationLane(v.Slot) {
		return 1
	}
	return 0
}

func (w *combatWorld) choose(u *combatant) *combatant {
	intact := w.edgeIntact(u)
	var best, fallback *combatant
	bestRank := 0
	for i := range w.units {
		v := &w.units[i]
		if v.Side == u.Side || v.hp == 0 {
			continue
		}
		if distance(u.pos, v.pos) > reach(u.Stats.RangeBands) {
			if _, ok := w.nextStep(u, v); !ok {
				continue
			}
		}
		if fallback == nil || nearer(u, v, fallback) {
			fallback = v
		}
		rank := sector(u, v, intact)
		if rank != 0 && (best == nil || rank < bestRank || (rank == bestRank && prefer(u, v, best))) {
			best = v
			bestRank = rank
		}
	}
	if best != nil {
		return best
	}
	return fallback
}

func nearer(u, a, b *combatant) bool {
	ad, bd := distance(u.pos, a.pos), distance(u.pos, b.pos)
	if ad != bd {
		return ad < bd
	}
	return a.ID < b.ID
}

func prefer(u, a, b *combatant) bool {
	if u.Role == "finisher" {
		left, right := int64(a.hp)*int64(b.Stats.HP), int64(b.hp)*int64(a.Stats.HP)
		if left != right {
			return left < right
		}
	}
	return nearer(u, a, b)
}

func (w *combatWorld) survivors() [2]int {
	var n [2]int
	for i := range w.units {
		u := &w.units[i]
		if u.hp > 0 {
			n[u.Side]++
		}
	}
	return n
}
func (w *combatWorld) Eliminated() bool { n := w.survivors(); return n[0] == 0 || n[1] == 0 }
func (w *combatWorld) outcome() string {
	n := w.survivors()
	switch {
	case n[0] > 0 && n[1] == 0:
		return "attacker"
	case n[1] > 0 && n[0] == 0:
		return "defender"
	default:
		return "draw"
	}
}
