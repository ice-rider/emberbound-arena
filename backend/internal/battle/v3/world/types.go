// Package world is an authoritative, incremental battle.v3 virtual world.
// No HTTP, storage, wall clock, RNG-driven tie advantage, or client stats.
package world

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
)

const (
	AdapterVersion           = "classic-baseline-v1"
	WorldVersion             = "classic-snapshot-world-v1"
	TickMS                   = 50
	FieldWidth               = 13
	FieldHeight              = 7
	moveInterval      uint32 = 4
	signatureCooldown uint32 = 80
)

type Position struct{ X, Y int }
type Signature struct {
	ID, Effect, Target                                  string
	AttackBps, EnergyPoints, WindupTicks, RecoveryTicks int
}
type SecondarySkill struct {
	ID                                     string
	FirstReady, Cooldown, Windup, Recovery uint32
}
type Loadout struct {
	Actor         effects.Actor
	Role          string
	IntervalTicks uint32
	RangeBands    uint8
	Signature     Signature
	Secondary     *SecondarySkill
}
type ActionKind string

const (
	Move    ActionKind = "move"
	Cast    ActionKind = "cast"
	Release ActionKind = "release"
	Cancel  ActionKind = "cancel"
)

type ActionEvent struct {
	Kind                          ActionKind
	ActorID, SkillID              string
	Ordinal                       uint32
	Targets, LostTargets          []string
	From, To                      Position
	Windup, Recovery, ReleaseTick uint32
	Root                          *damage.RootAction
	Reason                        string
}
type FighterView struct {
	Actor                    effects.Actor
	Position                 Position
	Role                     string
	IntervalTicks            uint32
	RangeBands               uint8
	SignatureID, SecondaryID string
}
type TickResult struct {
	Tick    uint32
	Actions []ActionEvent
	Effects effects.TickResult
}
type Result struct {
	Initial, Final  []FighterView
	Ticks           []TickResult
	EndTick         uint32
	Outcome, Reason string
}
type castKind uint8

const (
	basicCast castKind = iota
	signatureCast
	secondaryCast
)

type pendingCast struct {
	kind                               castKind
	skillID                            string
	ordinal, windup, recovery, release uint32
	targets                            []string
	plan                               effects.SkillTargetPlan
	lockedEnemy                        string
}
type unit struct {
	loadout                                                Loadout
	pos                                                    Position
	readyAction, readyMove, readySignature, readySecondary uint32
	ordinals                                               [3]uint32
	pending                                                *pendingCast
	authoredSignature                                      bool
}
type State struct {
	life            *effects.State
	units           [10]unit
	terminal        bool
	outcome, reason string
}

var (
	id          = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")
	seedPattern = regexp.MustCompile("^[0-9a-f]{16}$")
)

func roleValid(r string) bool {
	switch r {
	case "anchor", "bulwark", "mender", "row-mender", "raider", "sweeper", "piercer", "disruptor", "finisher", "battery", "row-warden", "rear-mender", "line-breaker":
		return true
	default:
		return false
	}
}
func validSignature(s Signature) bool {
	if !id.MatchString(s.ID) || s.ID == "basic" || s.WindupTicks < 1 || s.WindupTicks > 120 || s.RecoveryTicks < 1 || s.RecoveryTicks > 120 {
		return false
	}
	switch s.Effect {
	case "physical", "arcane", "heal", "guard":
		if s.AttackBps < 1 || s.AttackBps > int(damage.MaxCoefficientBPS) || s.EnergyPoints != 0 {
			return false
		}
	case "drain", "energize":
		if s.AttackBps != 0 || s.EnergyPoints < 1 || s.EnergyPoints > 100 {
			return false
		}
	default:
		return false
	}
	switch s.Target {
	case "front-ally":
		return s.Effect == "guard"
	case "single-ally-rear", "wounded-ally", "own-front-row":
		return s.Effect == "guard" || s.Effect == "heal"
	case "opposite-rear":
		return s.Effect == "physical" || s.Effect == "arcane" || s.Effect == "drain"
	case "enemy-front-row":
		return s.Effect == "physical" || s.Effect == "arcane"
	case "enemy-front":
		return s.Effect == "physical" || s.Effect == "arcane" || s.Effect == "drain"
	case "weak-enemy":
		return s.Effect == "physical"
	case "ready-ally":
		return s.Effect == "energize"
	default:
		return false
	}
}
func validSecondary(s *SecondarySkill, signature string) bool {
	return s != nil && id.MatchString(s.ID) && s.ID != "basic" && s.ID != signature && s.FirstReady <= damage.MaxTick && s.Cooldown >= 1 && s.Cooldown <= damage.MaxTick && s.Windup >= 1 && s.Windup <= 120 && s.Recovery >= 1 && s.Recovery <= 120
}
func actorOrder(a, b effects.Actor) int {
	return cmp.Or(cmp.Compare(a.Slot.Side, b.Slot.Side), cmp.Compare(a.Slot.Number, b.Slot.Number))
}

// New accepts exactly one canonical ten-fighter resolved roster. A seed is
// validated for replay compatibility; these deterministic rules draw no RNG.
func New(c *effects.Catalog, loadouts []Loadout, seed string) (*State, error) {
	if c == nil || len(loadouts) != 10 || !seedPattern.MatchString(seed) {
		return nil, fmt.Errorf("invalid world config/seed")
	}
	s := &State{}
	ordered := slices.Clone(loadouts)
	slices.SortFunc(ordered, func(a, b Loadout) int { return actorOrder(a.Actor, b.Actor) })
	actors := make([]effects.Actor, 0, 10)
	var slots [2][5]bool
	var heroes [2]map[string]bool
	heroes[0] = make(map[string]bool)
	heroes[1] = make(map[string]bool)
	for i, l := range ordered {
		a := l.Actor
		if a.Slot.Side > damage.Defender || a.Slot.Number < 1 || a.Slot.Number > 5 || a.HP != a.MaxHP || a.MaxHP < 1 || a.MaxHP > damage.MaxStat || a.Attack < 1 || a.Attack > damage.MaxStat || a.Defense < 0 || a.Defense > damage.MaxStat || a.Resistance < 0 || a.Resistance > damage.MaxStat || a.Energy != 0 ||
			!roleValid(l.Role) || l.IntervalTicks < 4 || l.IntervalTicks > damage.MaxTick || l.RangeBands < 1 || l.RangeBands > 3 || !validSignature(l.Signature) {
			return nil, fmt.Errorf("invalid canonical world loadout %q", a.ID)
		}
		if slots[a.Slot.Side][a.Slot.Number-1] || heroes[a.Slot.Side][a.HeroID] {
			return nil, fmt.Errorf("duplicate hero or slot in formation")
		}
		slots[a.Slot.Side][a.Slot.Number-1] = true
		heroes[a.Slot.Side][a.HeroID] = true
		if l.Signature.Effect == "guard" && max(1, a.Attack*int64(l.Signature.AttackBps)/damage.Basis) > damage.MaxStat {
			return nil, fmt.Errorf("legacy guard exceeds authored shield bound")
		}
		authored := c.TriggeredDefinitions(a.HeroID, effects.Signature)
		if len(authored) > 0 && (len(authored) != 1 || !EquivalentSignature(l.Signature, authored[0])) {
			return nil, fmt.Errorf("ambiguous/non-equivalent authored primary for %s", a.HeroID)
		}
		if len(authored) == 0 {
			proposals, err := legacyActions(a, l.Signature, 1, []string{a.ID})
			if err != nil {
				return nil, err
			}
			for _, p := range proposals {
				if !id.MatchString(p.Effect.ID) || c.HasDefinition(p.Effect.ID) {
					return nil, fmt.Errorf("invalid/colliding resolved legacy effect ID")
				}
			}
		}
		second := c.TriggeredDefinitions(a.HeroID, effects.Secondary)
		if (l.Secondary != nil) != (len(second) > 0) || l.Secondary != nil && !validSecondary(l.Secondary, l.Signature.ID) {
			return nil, fmt.Errorf("secondary schedule/catalogue mismatch")
		}
		var ready uint32
		if l.Secondary != nil {
			copy := *l.Secondary
			l.Secondary = &copy
			ready = copy.FirstReady
		}
		s.units[i] = unit{loadout: l, pos: origin(a.Slot), readySecondary: ready, authoredSignature: len(authored) == 1}
		actors = append(actors, a)
	}
	life, err := effects.NewState(c, actors)
	if err != nil {
		return nil, err
	}
	s.life = life
	return s, nil
}
func (s *State) NextTick() uint32 { return s.life.NextTick() }
func (s *State) Terminal() bool   { return s.terminal }
func (s *State) Outcome() string  { return s.outcome }
func (s *State) Reason() string   { return s.reason }
func (s *State) View() []FighterView {
	actors := s.life.Actors()
	return s.views(actors)
}
func (s *State) views(actors []effects.Actor) []FighterView {
	byID := make(map[string]effects.Actor, len(actors))
	for _, a := range actors {
		byID[a.ID] = a
	}
	out := make([]FighterView, 0, len(s.units))
	for _, u := range s.units {
		l := u.loadout
		secondary := ""
		if l.Secondary != nil {
			secondary = l.Secondary.ID
		}
		out = append(out, FighterView{Actor: byID[l.Actor.ID], Position: u.pos, Role: l.Role, IntervalTicks: l.IntervalTicks, RangeBands: l.RangeBands, SignatureID: l.Signature.ID, SecondaryID: secondary})
	}
	return out
}

// Simulate is an offline convenience wrapper. The incremental State.Step
// remains the authoritative seam for the future command adapter.
func Simulate(ctx context.Context, c *effects.Catalog, loadouts []Loadout, seed string) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	s, err := New(c, loadouts, seed)
	if err != nil {
		return Result{}, err
	}
	out := Result{Initial: s.View()}
	for !s.Terminal() {
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
		var tick TickResult
		s, tick, err = s.Step()
		if err != nil {
			return Result{}, err
		}
		out.Ticks = append(out.Ticks, tick)
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	out.Final = s.View()
	out.EndTick = s.NextTick() - 1
	out.Outcome = s.Outcome()
	out.Reason = s.Reason()
	return out, nil
}
