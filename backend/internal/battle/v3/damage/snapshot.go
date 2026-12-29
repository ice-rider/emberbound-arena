package damage

import (
	"cmp"
	"fmt"
	"slices"
)

type Fighter struct {
	ID                                     string
	Slot                                   Slot
	HP, MaxHP, Attack, Defense, Resistance int64
}

type Stage string
type StackPolicy string

const (
	Outgoing           Stage       = "outgoing"
	Incoming           Stage       = "incoming"
	Replace            StackPolicy = "replace"
	Stack              StackPolicy = "stack"
	StrongestSingleHit             = "strongest-single-hit"
)

type Group struct {
	ID        string
	Stage     Stage
	Policy    StackPolicy
	MaxStacks uint8
}

// Modifier is an eligible application at the current tick boundary. The
// lifecycle layer owns expiry, dispel, pending eligibility and reaction
// scheduling. This layer chooses stacking winners from those candidates.
type Modifier struct {
	Key                                            ActionKey
	SourceID, TargetID, SkillID, EffectID, GroupID string
	StartTick, EndTick                             uint32
	FactorBPS                                      int64
	Priority                                       uint8
}

// Shield is an eligible, resolved-strength application. No duration refresh
// or carry-over of a depleted shield is performed by the damage resolver.
type Shield struct {
	Key                                   ActionKey
	SourceID, TargetID, SkillID, EffectID string
	StartTick, EndTick                    uint32
	Points                                int64
	Priority                              uint8
	Mode                                  string
}

type SnapshotInput struct {
	Tick      uint32
	Fighters  []Fighter
	Groups    []Group
	Modifiers []Modifier
	Shields   []Shield
}

// ModifierProofs is a read-only view over the selected modifier evidence.
// Value access avoids copying the same evidence per impact; Copy detaches
// the slice for adapters which need a collection. No mutable slice escapes.
type ModifierProofs struct{ modifiers []Modifier }

func (p ModifierProofs) Len() int          { return len(p.modifiers) }
func (p ModifierProofs) At(i int) Modifier { return p.modifiers[i] }
func (p ModifierProofs) Copy() []Modifier  { return slices.Clone(p.modifiers) }

type selectedStage struct {
	modifiers []Modifier
	product   fraction
}

type unit struct {
	Fighter
	outgoing, incoming selectedStage
	shield             *Shield
}

// Snapshot is constructed once, owns all its data, and may be reused safely
// for multiple read-only resolutions. Applying the result requires a new
// snapshot in the caller; no combatant pointer escapes.
type Snapshot struct {
	tick     uint32
	units    map[string]*unit
	slots    map[Slot]string
	groups   map[string]Group
	replaced []Shield
}

// Tick is the boundary represented by this snapshot.
func (s *Snapshot) Tick() uint32 { return s.tick }

// SelectedModifiers exposes only the already-arbitrated immutable modifier
// evidence. Lifecycle/UI callers can distinguish effective and waiting
// candidates without reimplementing stack arbitration. At/Copy return values,
// never an alias to the snapshot's internal slice.
func (s *Snapshot) SelectedModifiers(targetID string, stage Stage) ModifierProofs {
	if u := s.units[targetID]; u != nil {
		switch stage {
		case Outgoing:
			return ModifierProofs{u.outgoing.modifiers}
		case Incoming:
			return ModifierProofs{u.incoming.modifiers}
		}
	}
	return ModifierProofs{}
}

// ActiveShield returns the winner as a value for the lifecycle owner.
func (s *Snapshot) ActiveShield(targetID string) (Shield, bool) {
	if u := s.units[targetID]; u != nil && u.shield != nil {
		return *u.shield, true
	}
	return Shield{}, false
}

// ReplacedShields returns losing eligible shield applications. The caller
// records their replacement and must not reactivate them in a later tick.
func (s *Snapshot) ReplacedShields() []Shield { return slices.Clone(s.replaced) }

func validWindow(start, end, tick uint32) bool {
	return start <= tick && tick < end && end-start <= MaxTick+1
}

func NewSnapshot(in SnapshotInput) (*Snapshot, error) {
	if in.Tick > MaxTick || len(in.Fighters) == 0 || len(in.Fighters) > 10 || len(in.Groups) > MaxGroups {
		return nil, fmt.Errorf("invalid snapshot size/tick")
	}
	s := &Snapshot{tick: in.Tick, units: make(map[string]*unit, len(in.Fighters)),
		slots: make(map[Slot]string, len(in.Fighters)), groups: make(map[string]Group, len(in.Groups))}
	for _, f := range in.Fighters {
		if !identifierPattern.MatchString(f.ID) || !f.Slot.valid() || f.MaxHP <= 0 || f.MaxHP > MaxStat ||
			f.HP < 0 || f.HP > f.MaxHP || f.Attack < 1 || f.Attack > MaxStat ||
			f.Defense < 0 || f.Defense > MaxStat || f.Resistance < 0 || f.Resistance > MaxStat {
			return nil, fmt.Errorf("invalid fighter %q", f.ID)
		}
		if s.units[f.ID] != nil {
			return nil, fmt.Errorf("duplicate fighter %q", f.ID)
		}
		if _, ok := s.slots[f.Slot]; ok {
			return nil, fmt.Errorf("duplicate formation slot")
		}
		s.units[f.ID] = &unit{Fighter: f}
		s.slots[f.Slot] = f.ID
	}
	for _, g := range in.Groups {
		if !effectIDPattern.MatchString(g.ID) || (g.Stage != Outgoing && g.Stage != Incoming) ||
			(g.Policy != Replace && g.Policy != Stack) || g.MaxStacks < 1 || g.MaxStacks > MaxStacks ||
			(g.Policy == Replace && g.MaxStacks != 1) {
			return nil, fmt.Errorf("invalid modifier group %q", g.ID)
		}
		if _, ok := s.groups[g.ID]; ok {
			return nil, fmt.Errorf("duplicate modifier group %q", g.ID)
		}
		s.groups[g.ID] = g
	}
	keys := make(map[ActionKey]bool, len(in.Modifiers)+len(in.Shields))
	for _, m := range in.Modifiers {
		if keys[m.Key] {
			return nil, fmt.Errorf("duplicate status action key")
		}
		keys[m.Key] = true
	}
	for _, g := range in.Shields {
		if keys[g.Key] {
			return nil, fmt.Errorf("duplicate status action key")
		}
		keys[g.Key] = true
	}
	if err := s.selectModifiers(in.Modifiers); err != nil {
		return nil, err
	}
	if err := s.selectShields(in.Shields); err != nil {
		return nil, err
	}
	return s, nil
}

type applicationPair struct{ source, target, effect string }
type targetGroup struct{ target, group string }

func (s *Snapshot) newer(k ActionKey, start uint32, skill string, oldKey ActionKey, oldStart uint32, oldSkill string, source, target Fighter, effect string) bool {
	return start > oldStart || start == oldStart &&
		rank(k, source, target, skill, effect).Compare(rank(oldKey, source, target, oldSkill, effect)) < 0
}

func (s *Snapshot) selectModifiers(input []Modifier) error {
	pairs := make(map[applicationPair]Modifier)
	defs := make(map[string]Modifier)
	for _, m := range input {
		source, target := s.units[m.SourceID], s.units[m.TargetID]
		if _, ok := s.groups[m.GroupID]; !ok || source == nil || target == nil || target.HP == 0 ||
			m.FactorBPS < 0 || m.FactorBPS > MaxFactorBPS || m.Priority > 100 ||
			!validWindow(m.StartTick, m.EndTick, s.tick) {
			return fmt.Errorf("invalid eligible modifier %q", m.EffectID)
		}
		if err := s.validateKey(m.Key, source.Fighter, target.Fighter, m.SkillID, m.EffectID); err != nil {
			return err
		}
		if def, ok := defs[m.EffectID]; ok && (def.GroupID != m.GroupID || def.FactorBPS != m.FactorBPS || def.Priority != m.Priority) {
			return fmt.Errorf("conflicting definition of modifier %q", m.EffectID)
		}
		defs[m.EffectID] = m
		p := applicationPair{m.SourceID, m.TargetID, m.EffectID}
		if old, ok := pairs[p]; !ok || s.newer(m.Key, m.StartTick, m.SkillID, old.Key, old.StartTick, old.SkillID, source.Fighter, target.Fighter, m.EffectID) {
			pairs[p] = m
		}
	}
	if len(defs) > 128 {
		return fmt.Errorf("too many modifier definitions")
	}
	candidates := make(map[targetGroup][]Modifier)
	for _, m := range pairs {
		key := targetGroup{m.TargetID, m.GroupID}
		candidates[key] = append(candidates[key], m)
	}
	for key, groupMods := range candidates {
		target := s.units[key.target]
		group := s.groups[key.group]
		slices.SortFunc(groupMods, func(a, b Modifier) int {
			x, y := s.units[a.SourceID].Slot, s.units[b.SourceID].Slot
			return cmp.Or(cmp.Compare(b.Priority, a.Priority), cmp.Compare(a.EffectID, b.EffectID),
				cmp.Compare(relative(x.Side, target.Slot.Side), relative(y.Side, target.Slot.Side)),
				cmp.Compare(x.Number, y.Number))
		})
		dest := &target.incoming
		if group.Stage == Outgoing {
			dest = &target.outgoing
		}
		dest.modifiers = append(dest.modifiers, groupMods[:min(len(groupMods), int(group.MaxStacks))]...)
	}
	for _, u := range s.units {
		for _, stage := range []*selectedStage{&u.outgoing, &u.incoming} {
			// Canonical modifier provenance, not an order of multiplication.
			slices.SortFunc(stage.modifiers, func(a, b Modifier) int {
				x, y := s.units[a.SourceID].Slot, s.units[b.SourceID].Slot
				return cmp.Or(cmp.Compare(a.GroupID, b.GroupID), cmp.Compare(a.EffectID, b.EffectID),
					cmp.Compare(relative(x.Side, u.Slot.Side), relative(y.Side, u.Slot.Side)), cmp.Compare(x.Number, y.Number))
			})
			stage.product = stageProduct(stage.modifiers)
		}
	}
	return nil
}

func (s *Snapshot) selectShields(input []Shield) error {
	pairs := make(map[applicationPair]Shield)
	for _, g := range input {
		source, target := s.units[g.SourceID], s.units[g.TargetID]
		if source == nil || target == nil || target.HP == 0 || source.Slot.Side != target.Slot.Side ||
			g.Points < 1 || g.Points > MaxStat || g.Priority > 100 || g.Mode != StrongestSingleHit ||
			!validWindow(g.StartTick, g.EndTick, s.tick) {
			return fmt.Errorf("invalid eligible shield %q", g.EffectID)
		}
		if err := s.validateKey(g.Key, source.Fighter, target.Fighter, g.SkillID, g.EffectID); err != nil {
			return err
		}
		p := applicationPair{g.SourceID, g.TargetID, g.EffectID}
		if old, ok := pairs[p]; ok {
			if !s.newer(g.Key, g.StartTick, g.SkillID, old.Key, old.StartTick, old.SkillID, source.Fighter, target.Fighter, g.EffectID) {
				s.replaced = append(s.replaced, g)
				continue
			}
			s.replaced = append(s.replaced, old)
		}
		pairs[p] = g
	}
	for _, g := range pairs {
		u := s.units[g.TargetID]
		if old := u.shield; old != nil {
			if s.compareShields(g, *old) >= 0 {
				s.replaced = append(s.replaced, g)
				continue
			}
			s.replaced = append(s.replaced, *old)
		}
		copy := g
		u.shield = &copy
	}
	slices.SortFunc(s.replaced, func(a, b Shield) int {
		if c := cmp.Compare(a.TargetID, b.TargetID); c != 0 {
			return c
		}
		target := s.units[a.TargetID].Fighter
		return rank(a.Key, s.units[a.SourceID].Fighter, target, a.SkillID, a.EffectID).
			Compare(rank(b.Key, s.units[b.SourceID].Fighter, target, b.SkillID, b.EffectID))
	})
	return nil
}

func (s *Snapshot) compareShields(a, b Shield) int {
	return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(b.Priority, a.Priority),
		cmp.Compare(b.EndTick, a.EndTick), cmp.Compare(a.EffectID, b.EffectID),
		cmp.Compare(s.units[a.SourceID].Slot.Number, s.units[b.SourceID].Slot.Number))
}

// FrozenOffense stores the source snapshot for a persistent periodic effect.
// It is opaque, immutable, and can be reused after the source's KO; each tick
// still reads the current recipient's mitigation, incoming stage and shield.
type FrozenOffense struct {
	source                      Fighter
	skillID, effectID, targetID string
	channel                     Channel
	coefficientBPS              int64
	captureTick                 uint32
	application                 ActionKey
	stage                       selectedStage
}

// FreezeOffense captures the outgoing proof at release (not activation or a
// later DoT tick). It also pins the authored channel/coefficient, which
// the caller must supply from the validated server catalogue. The caller
// owns the periodic-effect lifecycle.
func (s *Snapshot) FreezeOffense(sourceID, targetID, skillID, effectID string, application ActionKey, channel Channel, coefficientBPS int64) (*FrozenOffense, error) {
	source, target := s.units[sourceID], s.units[targetID]
	if source == nil || target == nil || source.HP == 0 || target.HP == 0 || source.Slot.Side == target.Slot.Side || application.Root.Kind != Cast || !channel.valid() || coefficientBPS < 1 || coefficientBPS > MaxCoefficientBPS {
		return nil, fmt.Errorf("invalid periodic release")
	}
	if err := s.validateKey(application, source.Fighter, target.Fighter, skillID, effectID); err != nil {
		return nil, err
	}
	if application.PathLen == 0 || application.isPeriodicOccurrence() {
		return nil, fmt.Errorf("periodic application must identify its original emission")
	}
	return &FrozenOffense{source: source.Fighter, skillID: skillID, effectID: effectID, targetID: targetID, channel: channel, coefficientBPS: coefficientBPS, captureTick: s.tick, application: application, stage: source.outgoing}, nil
}
