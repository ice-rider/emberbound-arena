package effects

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

// Status is a resolved instance. A modify instance not currently winning a
// stacking slot remains eligible until expiry/dispel; shield/control losers
// are removed permanently. Selected is the authoritative effective-state
// flag; waiting modify candidates remain eligible with Selected=false.
// Frozen proof ownership stays private (even an opaque exported pointer
// could be overwritten by assigning another complete value through it).
type Status struct {
	Origin     damage.Origin
	Definition Definition
	Start, End uint32
	Selected   bool
	frozen     *damage.FrozenOffense
}
type StatusEvent struct {
	Tick         uint32
	Kind, Reason string
	Status       Status
}
type removal struct {
	targetID string
	op       Op
}

// DispelRecord preserves every simultaneous cause of the boundary removal.
// Several proposals can remove the same eligible status without applying
// the operation twice.
type DispelRecord struct {
	Origin    damage.Origin
	Removes   Op
	AppliesAt uint32
}

func statusEvent(t uint32, kind, reason string, s Status) StatusEvent {
	return StatusEvent{Tick: t, Kind: kind, Reason: reason, Status: s}
}
func ended(t uint32, reason string, s Status) StatusEvent {
	kind := "ended"
	if s.Start == t {
		kind = "rejected"
	}
	return statusEvent(t, kind, reason, s)
}
func makeStatus(e emission, start uint32, release *damage.Snapshot) (Status, error) {
	s := Status{Origin: e.origin, Definition: e.def, Start: start, End: start + e.def.Ticks}
	if e.def.Op == Dot {
		if release == nil {
			return Status{}, fmt.Errorf("missing periodic release snapshot")
		}
		f, err := release.FreezeOffense(e.origin.SourceID, e.origin.TargetID, e.origin.SkillID, e.def.ID, e.origin.Key, e.def.Channel, e.def.CoefficientBPS)
		if err != nil {
			return Status{}, err
		}
		s.frozen = f
	}
	return s, nil
}

// Shared immutable slices are copied only on their first actual removal.
func filterStatus(t uint32, active []Status, reason func(Status) string) ([]Status, []StatusEvent) {
	var out []Status
	var events []StatusEvent
	changed := false
	for i, s := range active {
		if why := reason(s); why != "" {
			if !changed {
				out = make([]Status, 0, len(active)-1)
				out = append(out, active[:i]...)
				changed = true
			}
			events = append(events, ended(t, why, s))
		} else if changed {
			out = append(out, s)
		}
	}
	if !changed {
		return active, nil
	}
	return out, events
}
func cleanup(t uint32, actors map[string]Actor, active []Status) ([]Status, []StatusEvent) {
	return filterStatus(t, active, func(s Status) string {
		switch {
		case s.End <= t:
			return "expired"
		case actors[s.Origin.TargetID].HP == 0:
			return "target-ko"
		case actors[s.Origin.SourceID].HP == 0 && s.Definition.SourceDeath == Remove:
			return "source-ko"
		default:
			return ""
		}
	})
}
func dispelOld(t uint32, active []Status, removals []DispelRecord) ([]Status, []StatusEvent) {
	if len(removals) == 0 {
		return active, nil
	}
	wanted := make(map[removal]bool, len(removals))
	for _, r := range removals {
		wanted[removal{r.Origin.TargetID, r.Removes}] = true
	}
	return filterStatus(t, active, func(s Status) string {
		if s.Definition.Dispellable && wanted[removal{s.Origin.TargetID, s.Definition.Op}] {
			return "dispelled"
		}
		return ""
	})
}

type application struct{ source, target, effect string }

func newer(a, b Status, actors map[string]Actor) bool {
	return a.Start > b.Start || a.Start == b.Start && effectRank(a.Origin, actors).Compare(effectRank(b.Origin, actors)) < 0
}
func compareControl(a, b Status, actors map[string]Actor) int {
	aa, bb, target := actors[a.Origin.SourceID], actors[b.Origin.SourceID], actors[a.Origin.TargetID]
	return cmp.Or(cmp.Compare(b.Definition.Priority, a.Definition.Priority), cmp.Compare(b.End, a.End),
		cmp.Compare(a.Definition.ID, b.Definition.ID), cmp.Compare(relation(aa.Slot.Side, target.Slot.Side), relation(bb.Slot.Side, target.Slot.Side)), cmp.Compare(aa.Slot.Number, bb.Slot.Number))
}
func statusOrder(a, b Status, actors map[string]Actor) int {
	targetA, targetB := actors[a.Origin.TargetID], actors[b.Origin.TargetID]
	return cmp.Or(actorOrder(targetA, targetB), cmp.Compare(a.Definition.Op, b.Definition.Op), effectRank(a.Origin, actors).Compare(effectRank(b.Origin, actors)))
}

func arbitrate(t uint32, actors map[string]Actor, old, newStatuses []Status) ([]Status, []StatusEvent, error) {
	// Old statuses were already arbitrated at an earlier boundary. Cleanup
	// can remove them but cannot introduce a conflicting pair or control.
	if len(newStatuses) == 0 {
		return old, nil, nil
	}
	pairs := make(map[application]Status, len(newStatuses))
	keys := make(map[damage.ActionKey]bool, len(newStatuses))
	var events []StatusEvent
	for _, s := range newStatuses {
		if s.Start != t || s.End <= t {
			return nil, nil, fmt.Errorf("invalid eligible status interval")
		}
		if keys[s.Origin.Key] {
			return nil, nil, fmt.Errorf("duplicate status key")
		}
		keys[s.Origin.Key] = true
		if actors[s.Origin.TargetID].HP == 0 {
			events = append(events, ended(t, "target-ko", s))
			continue
		}
		if actors[s.Origin.SourceID].HP == 0 && s.Definition.SourceDeath == Remove {
			events = append(events, ended(t, "source-ko", s))
			continue
		}
		key := application{s.Origin.SourceID, s.Origin.TargetID, s.Definition.ID}
		if prev, ok := pairs[key]; ok {
			if !newer(s, prev, actors) {
				events = append(events, ended(t, "replaced", s))
				continue
			}
			events = append(events, ended(t, "replaced", prev))
		}
		pairs[key] = s
	}
	if len(pairs) == 0 {
		sortStatusEvents(events, actors)
		return old, events, nil
	}
	out := make([]Status, 0, len(old)+len(pairs))
	controls := make(map[string]Status)
	add := func(s Status) {
		if s.Definition.Op != Control {
			out = append(out, s)
			return
		}
		if prior, ok := controls[s.Origin.TargetID]; ok {
			if compareControl(s, prior, actors) >= 0 {
				events = append(events, ended(t, "replaced", s))
				return
			}
			events = append(events, ended(t, "replaced", prior))
		}
		controls[s.Origin.TargetID] = s
	}
	for _, s := range old {
		if keys[s.Origin.Key] {
			return nil, nil, fmt.Errorf("duplicate status key")
		}
		key := application{s.Origin.SourceID, s.Origin.TargetID, s.Definition.ID}
		if candidate, ok := pairs[key]; ok {
			if newer(candidate, s, actors) {
				events = append(events, ended(t, "replaced", s))
				continue
			}
			events = append(events, ended(t, "replaced", candidate))
			delete(pairs, key)
		}
		add(s)
	}
	for _, s := range pairs {
		add(s)
	}
	for _, s := range controls {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Status) int { return statusOrder(a, b, actors) })
	sortStatusEvents(events, actors)
	return out, events, nil
}
func makeDamageSnapshot(t uint32, c *Catalog, actors map[string]Actor, active []Status) (*damage.Snapshot, error) {
	in := damage.SnapshotInput{Tick: t, Groups: c.groups, Fighters: make([]damage.Fighter, 0, len(actors))}
	for _, a := range orderedActors(actors) {
		in.Fighters = append(in.Fighters, a.Fighter)
	}
	modCount, shieldCount := 0, 0
	for _, st := range active {
		switch st.Definition.Op {
		case Modify:
			modCount++
		case Shield:
			shieldCount++
		}
	}
	if modCount > 0 {
		in.Modifiers = make([]damage.Modifier, 0, modCount)
	}
	if shieldCount > 0 {
		in.Shields = make([]damage.Shield, 0, shieldCount)
	}
	for _, s := range active {
		e, o := s.Definition, s.Origin
		switch e.Op {
		case Modify:
			in.Modifiers = append(in.Modifiers, damage.Modifier{Key: o.Key, SourceID: o.SourceID, TargetID: o.TargetID, SkillID: o.SkillID, EffectID: e.ID,
				GroupID: e.Group, StartTick: s.Start, EndTick: s.End, FactorBPS: e.FactorBPS, Priority: e.Priority})
		case Shield:
			in.Shields = append(in.Shields, damage.Shield{Key: o.Key, SourceID: o.SourceID, TargetID: o.TargetID, SkillID: o.SkillID, EffectID: e.ID,
				StartTick: s.Start, EndTick: s.End, Points: e.Points, Priority: e.Priority, Mode: e.Mode})
		}
	}
	return damage.NewSnapshot(in)
}
func removeShields(t uint32, active []Status, shields []damage.Shield, reason string) ([]Status, []StatusEvent) {
	if len(shields) == 0 {
		return active, nil
	}
	keys := make(map[damage.ActionKey]bool, len(shields))
	for _, sh := range shields {
		keys[sh.Key] = true
	}
	out := make([]Status, 0, len(active))
	var events []StatusEvent
	for _, s := range active {
		if s.Definition.Op == Shield && keys[s.Origin.Key] {
			kind := "ended"
			if reason == "replaced" && s.Start == t {
				kind = "rejected"
			}
			events = append(events, statusEvent(t, kind, reason, s))
			continue
		}
		out = append(out, s)
	}
	return out, events
}

func effectiveStatuses(ss []Status) []Status {
	var out []Status
	for _, s := range ss {
		if s.Selected {
			out = append(out, s)
		}
	}
	return out
}

// markSelected reads the actual #139 selection; it never recalculates stack
// winners. Keep the active slice structurally shared unless a flag changes.
// New waiting candidates and later promotions/suppressions have distinct
// presentation events and never implicitly refresh duration.
func markSelected(tick uint32, actors map[string]Actor, eligible []Status, snapshot *damage.Snapshot) ([]Status, []StatusEvent) {
	selected := make(map[damage.ActionKey]bool)
	for id := range actors {
		for _, stage := range []damage.Stage{damage.Incoming, damage.Outgoing} {
			proof := snapshot.SelectedModifiers(id, stage)
			for i := 0; i < proof.Len(); i++ {
				selected[proof.At(i).Key] = true
			}
		}
	}
	out := eligible
	copied := false
	var events []StatusEvent
	for i, s := range eligible {
		effective := s.Definition.Op != Modify || selected[s.Origin.Key]
		changed := s.Selected != effective
		if changed {
			if !copied {
				out = slices.Clone(eligible)
				copied = true
			}
			s.Selected = effective
			out[i] = s
		}
		switch {
		case s.Start == tick:
			kind, reason := "applied", ""
			if !effective {
				kind, reason = "waiting", "stack-limit"
			}
			events = append(events, statusEvent(tick, kind, reason, s))
		case changed && effective:
			events = append(events, statusEvent(tick, "promoted", "stack-slot", s))
		case changed && !effective:
			events = append(events, statusEvent(tick, "suppressed", "stack-limit", s))
		}
	}
	return out, events
}
