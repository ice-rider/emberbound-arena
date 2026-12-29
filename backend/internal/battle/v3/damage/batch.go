package damage

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

type Channel string

const (
	Physical Channel = "physical"
	Arcane   Channel = "arcane"
)

func (c Channel) valid() bool { return c == Physical || c == Arcane }

type Origin struct {
	Key                                   ActionKey
	SourceID, TargetID, SkillID, EffectID string
	ParentEventID                         string
	Depth                                 uint8
}

type DamageIntent struct {
	Origin
	Channel        Channel
	CoefficientBPS int64
	Frozen         *FrozenOffense
}

type HealIntent struct {
	Origin
	CoefficientBPS int64
}

type DamageResolved struct {
	Origin
	sourceSlot                         uint8
	rootRole                           Relation
	Channel                            Channel
	Attack, CoefficientBPS, Mitigation int64

	Outgoing, Incoming             ModifierProofs
	FrozenApplication              *ActionKey
	Unshielded, Absorbed, HPIntent int64
	Shield                         *Shield
	// ActualLoss is a net batch attribution, not damage before healing or
	// overkill. Its sum for a target equals the actual fall in HP.
	ActualLoss int64
}

// ImpactRank returns a stable, side-relative comparison key for subsequent
// reaction qualification; it does not store a second copy of the ActionKey.
func (h DamageResolved) ImpactRank() ImpactRank {
	return ImpactRank{SourceSlot: h.sourceSlot, SkillID: h.SkillID, EffectID: h.EffectID, RootRole: h.rootRole, Key: h.Key}
}

type HealResolved struct {
	Origin
	Attack, CoefficientBPS, Amount int64
}

type TargetDelta struct {
	TargetID                        string
	BeforeHP, AfterHP, Damage, Heal int64
	Knockout                        bool
	// The greatest positive attribution, then ImpactRank. This is also the
	// cause of a knockout or HP threshold crossing, when either occurs.
	PrimaryLoss *ActionKey
}

type Result struct {
	Tick            uint32
	Hits            []DamageResolved
	Heals           []HealResolved
	Targets         []TargetDelta
	ConsumedShields []Shield
}

func (s *Snapshot) validateOrigin(o Origin, coefficient int64, seen map[ActionKey]bool) (*unit, *unit, error) {
	source, target := s.units[o.SourceID], s.units[o.TargetID]
	if source == nil || target == nil || o.Key.Root.Kind == BattleStart || o.Depth > MaxDepth || o.Depth > 0 && o.ParentEventID == "" ||
		coefficient < 1 || coefficient > MaxCoefficientBPS {
		return nil, nil, fmt.Errorf("invalid intent")
	}
	if err := s.validateKey(o.Key, source.Fighter, target.Fighter, o.SkillID, o.EffectID); err != nil {
		return nil, nil, err
	}
	if seen[o.Key] {
		return nil, nil, fmt.Errorf("duplicate intent action key")
	}
	seen[o.Key] = true
	return source, target, nil
}

// Validate provenance before checking current HP: a malformed periodic
// occurrence must not be silently skipped just because its caster or
// target has already fallen. No partial batch escapes on failure.
func (s *Snapshot) validateFrozen(in DamageIntent, source *unit) error {
	frozen := in.Frozen
	if in.Key.isPeriodicOccurrence() != (frozen != nil) {
		return fmt.Errorf("periodic occurrence requires matching frozen offense")
	}
	if frozen == nil {
		return nil
	}
	if frozen.source.ID != source.ID || frozen.source.Slot != source.Slot ||
		frozen.skillID != in.SkillID || frozen.effectID != in.EffectID || frozen.targetID != in.TargetID ||
		frozen.channel != in.Channel || frozen.coefficientBPS != in.CoefficientBPS ||
		frozen.source.Attack < 1 || frozen.source.Attack > MaxStat || frozen.captureTick >= s.tick || in.ParentEventID == "" {
		return fmt.Errorf("invalid frozen offense")
	}
	periodKey := in.Key
	periodKey.Path[periodKey.PathLen-1].PeriodOrdinal = 0
	if periodKey != frozen.application {
		return fmt.Errorf("periodic occurrence does not match application")
	}
	for _, m := range frozen.stage.modifiers {
		group, ok := s.groups[m.GroupID]
		if !ok || group.Stage != Outgoing {
			return fmt.Errorf("frozen catalog differs")
		}
	}
	return nil
}

func (s *Snapshot) resolveHit(in DamageIntent, source, target *unit, scratch *arithmeticScratch) DamageResolved {
	attack, out := source.Attack, source.outgoing
	var frozenKey *ActionKey
	if frozen := in.Frozen; frozen != nil {
		attack, out = frozen.source.Attack, frozen.stage
		key := frozen.application
		frozenKey = &key
	}
	mitigation := target.Defense
	if in.Channel == Arcane {
		mitigation = target.Resistance
	}
	potential := scratch.potential(attack, in.CoefficientBPS, mitigation, out.product, target.incoming.product)
	return DamageResolved{Origin: in.Origin, sourceSlot: source.Slot.Number, rootRole: relative(in.Key.Root.Owner.Side, target.Slot.Side),
		Channel: in.Channel, Attack: attack, CoefficientBPS: in.CoefficientBPS, Mitigation: mitigation,
		Outgoing: ModifierProofs{out.modifiers}, Incoming: ModifierProofs{target.incoming.modifiers},
		FrozenApplication: frozenKey, Unshielded: potential, HPIntent: potential}
}

// ResolveBatch reads exactly one snapshot. It neither changes fighters nor
// consumes resources in the input; an error returns no partial result.
// Intents are already server-selected; fallen targets are not transferred.
func ResolveBatch(s *Snapshot, damage []DamageIntent, heals []HealIntent) (Result, error) {
	if s == nil || s.units == nil {
		return Result{}, fmt.Errorf("missing snapshot")
	}
	result := Result{Tick: s.tick}
	if len(damage) > 0 {
		result.Hits = make([]DamageResolved, 0, len(damage))
	}
	if len(heals) > 0 {
		result.Heals = make([]HealResolved, 0, len(heals))
	}
	var scratch arithmeticScratch
	seen := make(map[ActionKey]bool, len(damage)+len(heals))
	for _, in := range damage {
		source, target, err := s.validateOrigin(in.Origin, in.CoefficientBPS, seen)
		if err != nil {
			return Result{}, err
		}
		if source.Slot.Side == target.Slot.Side || !in.Channel.valid() {
			return Result{}, fmt.Errorf("invalid damage side/channel")
		}
		if err := s.validateFrozen(in, source); err != nil {
			return Result{}, err
		}
		if target.HP == 0 || source.HP == 0 && in.Frozen == nil {
			continue
		}
		hit := s.resolveHit(in, source, target, &scratch)
		if hit.Unshielded < 0 || hit.Unshielded > MaxHit {
			return Result{}, fmt.Errorf("damage arithmetic bound violated")
		}
		result.Hits = append(result.Hits, hit)
	}
	for _, in := range heals {
		source, target, err := s.validateOrigin(in.Origin, in.CoefficientBPS, seen)
		if err != nil {
			return Result{}, err
		}
		if source.Slot.Side != target.Slot.Side || in.Key.isPeriodicOccurrence() {
			return Result{}, fmt.Errorf("invalid heal side or periodic occurrence")
		}
		if source.HP == 0 || target.HP == 0 {
			continue
		}
		result.Heals = append(result.Heals, HealResolved{Origin: in.Origin, Attack: source.Attack,
			CoefficientBPS: in.CoefficientBPS, Amount: source.Attack * in.CoefficientBPS / Basis})
	}
	// Stable presentation order only; allocation/HP never depends on target ID
	// or relative ordering between different targets.
	slices.SortFunc(result.Hits, func(a, b DamageResolved) int {
		return cmp.Or(cmp.Compare(a.TargetID, b.TargetID), a.ImpactRank().Compare(b.ImpactRank()))
	})
	slices.SortFunc(result.Heals, func(a, b HealResolved) int {
		if c := cmp.Compare(a.TargetID, b.TargetID); c != 0 {
			return c
		}
		target := s.units[a.TargetID].Fighter
		return rank(a.Key, s.units[a.SourceID].Fighter, target, a.SkillID, a.EffectID).
			Compare(rank(b.Key, s.units[b.SourceID].Fighter, target, b.SkillID, b.EffectID))
	})
	for h, l := 0, 0; h < len(result.Hits) || l < len(result.Heals); {
		targetID := ""
		if h < len(result.Hits) {
			targetID = result.Hits[h].TargetID
		}
		if l < len(result.Heals) && (targetID == "" || result.Heals[l].TargetID < targetID) {
			targetID = result.Heals[l].TargetID
		}
		hEnd, lEnd := h, l
		for hEnd < len(result.Hits) && result.Hits[hEnd].TargetID == targetID {
			hEnd++
		}
		for lEnd < len(result.Heals) && result.Heals[lEnd].TargetID == targetID {
			lEnd++
		}
		delta, spent, err := settleTarget(s.units[targetID], result.Hits[h:hEnd], result.Heals[l:lEnd])
		if err != nil {
			return Result{}, err
		}
		result.Targets = append(result.Targets, delta)
		if spent != nil {
			result.ConsumedShields = append(result.ConsumedShields, *spent)
		}
		h, l = hEnd, lEnd
	}
	return result, nil
}

func addNonNegative(total, value int64) (int64, error) {
	if value < 0 || total < 0 || total > math.MaxInt64-value {
		return 0, fmt.Errorf("HP batch overflow")
	}
	return total + value, nil
}

func settleTarget(target *unit, hits []DamageResolved, heals []HealResolved) (TargetDelta, *Shield, error) {
	var spent *Shield
	// Exactly one strongest hit (earliest canonical rank if tied).
	if guard := target.shield; guard != nil {
		best := -1
		for i := range hits {
			if hits[i].Unshielded > 0 && (best < 0 || hits[i].Unshielded > hits[best].Unshielded ||
				hits[i].Unshielded == hits[best].Unshielded && hits[i].ImpactRank().Compare(hits[best].ImpactRank()) < 0) {
				best = i
			}
		}
		if best >= 0 {
			copy := *guard
			spent = &copy
			hit := &hits[best]
			hit.Shield = &copy
			hit.Absorbed = min(hit.Unshielded, guard.Points)
			hit.HPIntent -= hit.Absorbed
		}
	}
	delta := TargetDelta{TargetID: target.ID, BeforeHP: target.HP}
	for _, hit := range hits {
		var err error
		delta.Damage, err = addNonNegative(delta.Damage, hit.HPIntent)
		if err != nil {
			return TargetDelta{}, nil, err
		}
	}
	for _, heal := range heals {
		var err error
		delta.Heal, err = addNonNegative(delta.Heal, heal.Amount)
		if err != nil {
			return TargetDelta{}, nil, err
		}
	}
	// Difference is safe for two nonnegative int64 totals; clamp before
	// adding HP to avoid overflow even for enormous already validated sums.
	net := delta.Heal - delta.Damage
	delta.AfterHP = target.HP + min(target.MaxHP-target.HP, max(-target.HP, net))
	delta.Knockout = delta.AfterHP == 0 && target.HP > 0
	remaining := max(int64(0), target.HP-delta.AfterHP)
	if remaining == 0 {
		return delta, spent, nil
	}
	// Largest loss intent first, rank as tie-break. Sort indexes so the
	// independently canonical event presentation order is not disturbed.
	order := make([]int, len(hits))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(i, j int) int {
		return cmp.Or(cmp.Compare(hits[j].HPIntent, hits[i].HPIntent), hits[i].ImpactRank().Compare(hits[j].ImpactRank()))
	})
	for _, i := range order {
		if remaining == 0 || hits[i].HPIntent == 0 {
			break
		}
		amount := min(remaining, hits[i].HPIntent)
		hits[i].ActualLoss = amount
		remaining -= amount
		if delta.PrimaryLoss == nil {
			key := hits[i].Key
			delta.PrimaryLoss = &key
		}
	}
	return delta, spent, nil
}
