package replay

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
)

func hashValue(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic("closed causal identity cannot fail JSON encoding")
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func RootID(root damage.RootAction) string { return hashValue(root) }
func CastID(actor, skill string, ordinal uint32) string {
	return hashValue(struct {
		Actor, Skill string
		Ordinal      uint32
	}{actor, skill, ordinal})
}
func keyID(key *damage.ActionKey) string {
	if key == nil {
		return ""
	}
	return effects.EventID(*key)
}
func origin(o damage.Origin) Origin {
	step := o.Key.Path[o.Key.PathLen-1]
	return Origin{
		OriginID: effects.EventID(o.Key), RootID: RootID(o.Key.Root), ParentOriginID: o.ParentEventID,
		SourceID: o.SourceID, TargetID: o.TargetID, SkillID: o.SkillID, EffectID: o.EffectID,
		TokenKind: string(step.Token.Kind), BindingID: step.Token.BindingID, Depth: o.Depth, PeriodOrdinal: step.PeriodOrdinal,
	}
}
func modifiers(ps damage.ModifierProofs) []ModifierProof {
	out := make([]ModifierProof, 0, ps.Len())
	for i := 0; i < ps.Len(); i++ {
		p := ps.At(i)
		out = append(out, ModifierProof{OriginID: effects.EventID(p.Key), SourceID: p.SourceID, TargetID: p.TargetID,
			SkillID: p.SkillID, EffectID: p.EffectID, GroupID: p.GroupID, FactorBPS: p.FactorBPS,
			StartTick: p.StartTick, EndTick: p.EndTick})
	}
	return out
}
func hit(h damage.DamageResolved) DamageProof {
	out := DamageProof{Origin: origin(h.Origin), Channel: string(h.Channel), Attack: h.Attack,
		CoefficientBPS: h.CoefficientBPS, Mitigation: h.Mitigation, Outgoing: modifiers(h.Outgoing), Incoming: modifiers(h.Incoming),
		FrozenOriginID: keyID(h.FrozenApplication), Unshielded: h.Unshielded, Absorbed: h.Absorbed, HPIntent: h.HPIntent, ActualLoss: h.ActualLoss}
	if h.Shield != nil {
		p := h.Shield
		out.Shield = &ShieldProof{OriginID: effects.EventID(p.Key), SourceID: p.SourceID, TargetID: p.TargetID, SkillID: p.SkillID, EffectID: p.EffectID, Points: p.Points}
	}
	return out
}
func status(e effects.StatusEvent) StatusChange {
	s, d := e.Status, e.Status.Definition
	return StatusChange{Origin: origin(s.Origin), Transition: e.Kind, Reason: e.Reason, Op: string(d.Op), Selected: s.Selected,
		StartTick: s.Start, EndTick: s.End, Dispellable: d.Dispellable, SourceDeath: string(d.SourceDeath), Priority: d.Priority,
		GroupID: d.Group, FactorBPS: d.FactorBPS, Points: d.Points, Period: d.Period, Channel: string(d.Channel), CoefficientBPS: d.CoefficientBPS}
}
func reaction(r effects.Reaction, transition, reason string, targets []string) Reaction {
	root := RootID(r.ParentKey.Root)
	return Reaction{ReactionID: hashValue(struct{ RootID, OwnerID, BindingID string }{root, r.OwnerID, r.BindingID}), RootID: root,
		ParentOriginID: r.ParentEventID, BindingID: r.BindingID, OwnerID: r.OwnerID, LockedEnemyID: r.LockedEnemyID, Depth: r.Depth,
		Due: r.Due, ActualLoss: r.ActualLoss, Transition: transition, Targets: append(make([]string, 0, len(targets)), targets...), Reason: reason}
}

func dispel(r effects.DispelRecord, transition string) Dispel {
	return Dispel{Origin: origin(r.Origin), Transition: transition, Removes: string(r.Removes), AppliesAt: r.AppliesAt}
}

func energy(d effects.EnergyDelta) EnergySettlement {
	out := EnergySettlement{ActorID: d.ActorID, Stage: string(d.Stage), Before: d.Before, After: d.After,
		Effects: make([]EnergyEffect, 0, len(d.Contributions)), Intrinsic: make([]IntrinsicEnergy, 0, len(d.Intrinsic))}
	for _, e := range d.Contributions {
		out.Effects = append(out.Effects, EnergyEffect{Origin: origin(e.Origin), Points: e.Points})
	}
	for _, e := range d.Intrinsic {
		out.Intrinsic = append(out.Intrinsic, IntrinsicEnergy{Kind: string(e.Kind), Points: e.Points, SkillID: e.SkillID,
			Ordinal: e.Ordinal, OriginID: keyID(e.Key), ReleaseTick: e.ReleaseTick})
	}
	return out
}

// ProjectTick preserves the accepted lifecycle and world phases. Nothing
// infers a cast, movement, or damage from presentation events.
func ProjectTick(r effects.TickResult, actions, cancellations []Event, seq int) []Event {
	out := make([]Event, 0, len(actions)+len(r.StatusEvents)+len(r.Damage.Hits)+len(r.Damage.Targets))
	push := func(kind string, data any) {
		out = append(out, Event{Seq: seq + len(out), Tick: r.Tick, Kind: kind, Data: data})
	}
	for _, x := range r.Executed {
		transition := "executed"
		if x.Cancelled != "" {
			transition = "cancelled"
		}
		push("reaction", reaction(x.Reaction, transition, x.Cancelled, x.Targets))
	}
	for _, d := range r.AppliedDispels {
		push("dispel", dispel(d, "applied"))
	}
	for _, s := range r.StatusEvents {
		if s.Reason != "depleted" && s.Reason != "battle-end" {
			push("status", status(s))
		}
	}
	for _, e := range r.Energy {
		if e.Stage == effects.BoundaryEnergy {
			push("energy-settled", energy(e))
		}
	}
	// Declaration cost belongs between accepted declarations and releases,
	// not after the damage of a previously released signature.
	for _, a := range actions {
		if c, ok := a.Data.(Cast); a.Kind == "move" || ok && c.Transition == "declared" {
			push(a.Kind, a.Data)
		}
	}
	for _, e := range r.Energy {
		if e.Stage == effects.DeclarationEnergy {
			push("energy-settled", energy(e))
		}
	}
	for _, a := range actions {
		if c, ok := a.Data.(Cast); ok && c.Transition != "declared" {
			push(a.Kind, a.Data)
		}
	}
	for _, h := range r.Damage.Hits {
		push("damage-resolved", hit(h))
	}
	for _, h := range r.Damage.Heals {
		push("heal-resolved", HealProof{Origin: origin(h.Origin), Attack: h.Attack, CoefficientBPS: h.CoefficientBPS, Amount: h.Amount})
	}
	for _, d := range r.Damage.Targets {
		push("hp-settled", HPSettlement{TargetID: d.TargetID, Before: d.BeforeHP, After: d.AfterHP, Damage: d.Damage, Heal: d.Heal, Knockout: d.Knockout, PrimaryLossOriginID: keyID(d.PrimaryLoss)})
	}
	for _, e := range r.Energy {
		if e.Stage == effects.SettlementEnergy {
			push("energy-settled", energy(e))
		}
	}
	for _, a := range cancellations {
		push(a.Kind, a.Data)
	}
	for _, s := range r.StatusEvents {
		if s.Reason == "depleted" {
			push("status", status(s))
		}
	}
	for _, x := range r.Admitted {
		push("reaction", reaction(x, "admitted", "", nil))
	}
	for _, d := range r.ScheduledDispels {
		push("dispel", dispel(d, "scheduled"))
	}
	for _, x := range r.Cancelled {
		push("reaction", reaction(x, "cancelled", "battle-end", nil))
	}
	for _, d := range r.CancelledDispels {
		push("dispel", dispel(d, "cancelled"))
	}
	for _, s := range r.StatusEvents {
		if s.Reason == "battle-end" {
			push("status", status(s))
		}
	}
	return out
}

// Stream appends only complete ticks. Replay Seq cannot take part in action
// ranks or behavior. The caller must discard everything on failed simulation.
type Stream struct {
	events []Event
	next   uint32
}

func NewStream() *Stream { return &Stream{events: []Event{}} }
func (s *Stream) Append(r effects.TickResult, actions, cancellations []Event) bool {
	if r.Tick != s.next {
		return false
	}
	rows := ProjectTick(r, actions, cancellations, len(s.events))
	// A fixed upper bound protects the transport. Never return partial runs;
	// successful product fixtures must fit it without truncation.
	if len(rows) > 100000-len(s.events) {
		return false
	}
	s.events = append(s.events, rows...)
	s.next++
	return true
}
func (s *Stream) Events() []Event { return slices.Clone(s.events) }
