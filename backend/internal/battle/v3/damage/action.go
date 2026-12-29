// Package damage is the deterministic battle.v3 damage domain. It has no
// dependency on persistence, HTTP, randomness, wall time, or the v2 engine.
package damage

import (
	"cmp"
	"fmt"
	"regexp"
)

const (
	MaxTick  = 1800
	MaxDepth = 4
	MaxPath  = MaxDepth + 1 // root emission and at most four reaction edges
)

type Side uint8

const (
	Attacker Side = iota
	Defender
)

type Relation string

const (
	Ally  Relation = "ally"
	Enemy Relation = "enemy"
)

func relative(from, to Side) Relation {
	if from == to {
		return Ally
	}
	return Enemy
}

type Slot struct {
	Side   Side
	Number uint8
}

func (s Slot) valid() bool { return s.Side <= Defender && s.Number >= 1 && s.Number <= 5 }

type RootKind string

const (
	BattleStart RootKind = "battle-start"
	Cast        RootKind = "cast"
)

type RootAction struct {
	Owner   Slot
	Kind    RootKind
	Tick    uint32
	SkillID string
	Ordinal uint32
}

type TokenKind string

const (
	Direct  TokenKind = "direct"
	Binding TokenKind = "binding"
)

// ActionToken is a tagged union: an authored binding called "direct" or
// "basic" does not collide with a direct emission.
type ActionToken struct {
	Kind      TokenKind
	BindingID string
}

type ActionStep struct {
	Token         ActionToken
	EffectID      string
	EmitterRole   Relation
	EmitterSlot   uint8
	TargetRole    Relation
	TargetSlot    uint8
	PeriodOrdinal uint32
}

// ActionKey is a comparable value, not a mutable slice or a replay sequence.
// Unused path elements must be zero; this makes map-based duplicate detection
// identical to semantic equality.
type ActionKey struct {
	Root    RootAction
	Path    [MaxPath]ActionStep
	PathLen uint8
}

var (
	effectIDPattern   = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")
	identifierPattern = regexp.MustCompile("^[a-z][a-z0-9._-]{0,63}$")
)

func validRelation(r Relation) bool { return r == Ally || r == Enemy }

func (k ActionKey) validate(tick uint32) error {
	if !k.Root.Owner.valid() || (k.Root.Kind != Cast && k.Root.Kind != BattleStart) ||
		k.Root.Tick > tick || (k.Root.Kind == BattleStart && k.Root.Tick != 0) ||
		!identifierPattern.MatchString(k.Root.SkillID) || k.PathLen > MaxPath {
		return fmt.Errorf("invalid action root or path length")
	}
	for i, p := range k.Path {
		if i >= int(k.PathLen) {
			if p != (ActionStep{}) {
				return fmt.Errorf("nonzero unused action path")
			}
			continue
		}
		validToken := p.Token.Kind == Direct && p.Token.BindingID == "" ||
			p.Token.Kind == Binding && effectIDPattern.MatchString(p.Token.BindingID)
		if !validToken || !effectIDPattern.MatchString(p.EffectID) ||
			!validRelation(p.EmitterRole) || !validRelation(p.TargetRole) ||
			p.EmitterSlot < 1 || p.EmitterSlot > 5 || p.TargetSlot < 1 || p.TargetSlot > 5 ||
			p.PeriodOrdinal > MaxTick {
			return fmt.Errorf("invalid action path element %d", i)
		}
	}
	return nil
}

// isPeriodicOccurrence classifies the final emission only. A nonperiodic
// reaction can have a periodic ancestor in its earlier path elements.
func (k ActionKey) isPeriodicOccurrence() bool {
	return k.PathLen > 0 && k.Path[k.PathLen-1].PeriodOrdinal > 0
}

// ImpactRank is side-relative and comparable independent of traversal order.
// It is intended only for events targeting the same fighter, not for selecting
// across teams. Absolute side is present in ActionKey for identity alone.
type ImpactRank struct {
	SourceSlot uint8
	SkillID    string
	EffectID   string
	RootRole   Relation
	Key        ActionKey
}

func (r ImpactRank) Compare(other ImpactRank) int {
	a, b := r.Key.Root, other.Key.Root
	if c := cmp.Or(cmp.Compare(r.SourceSlot, other.SourceSlot),
		cmp.Compare(r.SkillID, other.SkillID), cmp.Compare(r.EffectID, other.EffectID),
		cmp.Compare(r.RootRole, other.RootRole), cmp.Compare(a.Owner.Number, b.Owner.Number),
		cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Tick, b.Tick),
		cmp.Compare(a.SkillID, b.SkillID), cmp.Compare(a.Ordinal, b.Ordinal)); c != 0 {
		return c
	}
	for i := 0; i < int(min(r.Key.PathLen, other.Key.PathLen)); i++ {
		x, y := r.Key.Path[i], other.Key.Path[i]
		if c := cmp.Or(cmp.Compare(x.Token.Kind, y.Token.Kind),
			cmp.Compare(x.Token.BindingID, y.Token.BindingID), cmp.Compare(x.EffectID, y.EffectID),
			cmp.Compare(x.EmitterRole, y.EmitterRole), cmp.Compare(x.EmitterSlot, y.EmitterSlot),
			cmp.Compare(x.TargetRole, y.TargetRole), cmp.Compare(x.TargetSlot, y.TargetSlot),
			cmp.Compare(x.PeriodOrdinal, y.PeriodOrdinal)); c != 0 {
			return c
		}
	}
	return cmp.Compare(r.Key.PathLen, other.Key.PathLen)
}

func rank(key ActionKey, source, target Fighter, skill, effect string) ImpactRank {
	return ImpactRank{SourceSlot: source.Slot.Number, SkillID: skill, EffectID: effect,
		RootRole: relative(key.Root.Owner.Side, target.Slot.Side), Key: key}
}

func (s *Snapshot) validateKey(k ActionKey, source, target Fighter, skill, effect string) error {
	if err := k.validate(s.tick); err != nil {
		return err
	}
	if _, ok := s.slots[k.Root.Owner]; !ok {
		return fmt.Errorf("unknown root owner")
	}
	if !identifierPattern.MatchString(skill) || !effectIDPattern.MatchString(effect) {
		return fmt.Errorf("invalid skill/effect ID")
	}
	if k.PathLen == 0 {
		if k.Root.Owner != source.Slot || k.Root.SkillID != skill {
			return fmt.Errorf("root-only action has different emitter/skill")
		}
		return nil
	}
	p := k.Path[k.PathLen-1]
	if p.EffectID != effect || p.EmitterRole != relative(k.Root.Owner.Side, source.Slot.Side) ||
		p.EmitterSlot != source.Slot.Number || p.TargetRole != relative(k.Root.Owner.Side, target.Slot.Side) ||
		p.TargetSlot != target.Slot.Number {
		return fmt.Errorf("action path does not identify emitter, effect and target")
	}
	return nil
}
