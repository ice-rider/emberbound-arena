package effects

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

// State is immutable. A virtual tick prepares a boundary and resolves only
// server-issued declarations for that tick, returning an independent state.
// The caller discards all battle results on any error.
type battleIdentity struct{ _ byte }

type State struct {
	identity        *battleIdentity
	catalog         *Catalog
	tick            uint32
	actors          map[string]Actor
	active, pending []Status
	dispels         []DispelRecord
	queue           []Reaction
	plans           map[string]SkillTargetPlan
	consumed        *consumption
	total           int
	terminal        bool
}

func NewState(c *Catalog, actors []Actor) (*State, error) {
	if c == nil || len(actors) < 2 || len(actors) > 10 {
		return nil, fmt.Errorf("invalid battle participants")
	}
	c = c.snapshot()
	s := &State{catalog: c, identity: &battleIdentity{}, actors: make(map[string]Actor, len(actors))}
	var sides [2]int
	for _, a := range actors {
		school, ok := c.roster[a.HeroID]
		if !ok || school != a.School || a.HP <= 0 || a.Energy < 0 || a.Energy > 100 || a.Slot.Side > damage.Defender {
			return nil, fmt.Errorf("invalid roster actor")
		}
		if _, duplicate := s.actors[a.ID]; duplicate {
			return nil, fmt.Errorf("duplicate fighter")
		}
		s.actors[a.ID] = a
		sides[a.Slot.Side]++
	}
	if sides[0] == 0 || sides[1] == 0 {
		return nil, fmt.Errorf("missing battle side")
	}
	if _, err := makeDamageSnapshot(0, c, s.actors, nil); err != nil {
		return nil, err
	}
	for _, a := range orderedActors(s.actors) {
		for _, b := range c.owners[a.HeroID] {
			if b.When != BattleStart {
				continue
			}
			e := c.effects[b.Effect]
			root := damage.ActionKey{Root: damage.RootAction{Owner: a.Slot, Kind: damage.BattleStart, SkillID: "battle-start"}}
			for _, target := range selectTargets(s.actors, a, e.Selector, "") {
				p, err := emit(root, a, target, "battle-start", e, damage.ActionToken{Kind: damage.Binding, BindingID: b.ID}, "", 0)
				if err != nil {
					return nil, err
				}
				status, err := makeStatus(p, 0, nil)
				if err != nil {
					return nil, err
				}
				s.pending = append(s.pending, status)
			}
		}
	}
	return s, nil
}
func (s *State) Terminal() bool         { return s.terminal }
func (s *State) NextTick() uint32       { return s.tick }
func (s *State) AdmittedReactions() int { return s.total }
func (s *State) Actors() []Actor        { return orderedActors(s.actors) }

// ActiveStatuses returns effective statuses from the last boundary only.
// EligibleStatuses includes waiting modifiers and their Selected flags.
func (s *State) ActiveStatuses() []Status   { return effectiveStatuses(s.active) }
func (s *State) EligibleStatuses() []Status { return slices.Clone(s.active) }

type ReactionExecution struct {
	Reaction  Reaction
	Targets   []string
	Cancelled string
}
type Frame struct {
	previous        *State
	planFrame       *frameIdentity
	tick            uint32
	actors          map[string]Actor
	active          []Status
	damage          *damage.Snapshot
	events          []StatusEvent
	prepared        []emission
	periodic        []damage.DamageIntent
	executed        []ReactionExecution
	boundaryDispels []DispelRecord
	boundaryEnergy  []EnergyDelta
}

// Actors and SignatureBlocked give an immutable boundary view for the server
// cast-start/movement adapter. Already released skill actions are NOT blocked.
func (f *Frame) Actors() []Actor { return orderedActors(f.actors) }
func (f *Frame) Tick() uint32    { return f.tick }
func (f *Frame) SignatureBlocked(actorID string) bool {
	for _, s := range f.active {
		if s.Origin.TargetID == actorID && s.Definition.Op == Control {
			return true
		}
	}
	return false
}
func (f *Frame) ActiveStatuses() []Status   { return effectiveStatuses(f.active) }
func (f *Frame) EligibleStatuses() []Status { return slices.Clone(f.active) }

// BeginTick does expiry/KO, common dispel, active+new arbitration, and then
// captures one immutable normal snapshot. Reactions admitted on the preceding
// tick select their targets at this boundary (no mid-tick recursion).
func (s *State) BeginTick() (*Frame, error) {
	if s == nil || s.terminal || s.tick > damage.MaxTick {
		return nil, fmt.Errorf("battle ended")
	}
	actors, regen := boundaryEnergy(s.tick, s.actors)
	// The frame itself owns its predecessor shell. All shared private
	// containers are immutable; replacing a caller's State value must not
	// rewrite an already prepared frame.
	previous := *s
	f := &Frame{previous: &previous, planFrame: &frameIdentity{}, tick: s.tick, actors: actors, boundaryEnergy: regen}
	old, events := cleanup(s.tick, f.actors, s.active)
	f.events = append(f.events, events...)
	removals := slices.Clone(s.dispels)
	for _, r := range removals {
		if r.AppliesAt != s.tick {
			return nil, fmt.Errorf("dispel due tick mismatch")
		}
	}
	var reactionStatuses []emission
	for _, r := range s.queue {
		if r.Due != s.tick {
			return nil, fmt.Errorf("reaction due tick mismatch")
		}
		owner, ok := f.actors[r.OwnerID]
		if !ok {
			return nil, fmt.Errorf("unknown reaction owner")
		}
		ex := ReactionExecution{Reaction: r}
		if owner.HP == 0 {
			ex.Cancelled = "owner-ko"
			f.executed = append(f.executed, ex)
			continue
		}
		binding, ok := s.catalog.bindingFor(owner, r.BindingID)
		if !ok {
			return nil, fmt.Errorf("unbound admitted reaction")
		}
		e := s.catalog.effects[binding.Effect]
		for _, target := range selectTargets(f.actors, owner, e.Selector, r.LockedEnemyID) {
			p, err := emit(r.ParentKey, owner, target, binding.ID, e, damage.ActionToken{Kind: damage.Binding, BindingID: binding.ID}, r.ParentEventID, r.Depth)
			if err != nil {
				return nil, err
			}
			ex.Targets = append(ex.Targets, target.ID)
			switch {
			case e.Op == Dispel:
				removals = append(removals, DispelRecord{Origin: p.origin, Removes: e.Removes, AppliesAt: s.tick})
			case statusOp(e.Op):
				reactionStatuses = append(reactionStatuses, p)
			default:
				f.prepared = append(f.prepared, p)
			}
		}
		if len(ex.Targets) == 0 {
			ex.Cancelled = "no-target"
		}
		f.executed = append(f.executed, ex)
	}
	slices.SortFunc(removals, func(a, b DispelRecord) int {
		return cmp.Or(actorOrder(f.actors[a.Origin.TargetID], f.actors[b.Origin.TargetID]), effectRank(a.Origin, f.actors).Compare(effectRank(b.Origin, f.actors)))
	})
	f.boundaryDispels = removals
	old, events = dispelOld(s.tick, old, removals)
	f.events = append(f.events, events...)
	newStatuses := slices.Clone(s.pending)
	var releaseSnapshot *damage.Snapshot
	for _, p := range reactionStatuses {
		// Reaction DoT captures the post-cleanup/dispel old outgoing view;
		// simultaneous newly activated status effects cannot change it.
		if p.def.Op == Dot && releaseSnapshot == nil {
			var err error
			releaseSnapshot, err = makeDamageSnapshot(s.tick, s.catalog, f.actors, old)
			if err != nil {
				return nil, err
			}
		}
		status, err := makeStatus(p, s.tick, releaseSnapshot)
		if err != nil {
			return nil, err
		}
		newStatuses = append(newStatuses, status)
	}
	for _, status := range newStatuses {
		if status.Start != s.tick {
			return nil, fmt.Errorf("status due tick mismatch")
		}
	}
	active, events, err := arbitrate(s.tick, f.actors, old, newStatuses)
	if err != nil {
		return nil, err
	}
	f.events = append(f.events, events...)
	f.damage, err = makeDamageSnapshot(s.tick, s.catalog, f.actors, active)
	if err != nil {
		return nil, err
	}
	f.active, events = removeShields(s.tick, active, f.damage.ReplacedShields(), "replaced")
	f.events = append(f.events, events...)
	f.active, events = markSelected(s.tick, f.actors, f.active, f.damage)
	f.events = append(f.events, events...)
	f.periodic = periodicIntents(s.tick, f.active)
	return f, nil
}

// SkillRelease is an already authorized release; selectors run against this
// frame, not a mutable world. The adapter assigns per-skill ordinal.
type SkillRelease struct {
	Plan                            SkillTargetPlan
	ActorID, SkillID, LockedEnemyID string
	When                            Trigger
	Ordinal                         uint32
}

// DirectAction is a trusted resolved legacy/basic proposal from the separate
// versioned server adapter (#141/#142), never an HTTP request. Legacy special
// selectors and precomputed shield strength live in that adapter. Only one
// selected target is accepted; no character-name dispatch is present here.
type DirectAction struct {
	SourceID, TargetID, SkillID string
	Ordinal                     uint32
	Effect                      Definition
}
type Declarations struct {
	SignatureStarts []SignatureStart
	TargetPlans     []SkillTargetPlan
	Releases        []SkillRelease
	Direct          []DirectAction
}

func (f *Frame) declarations(input Declarations) ([]emission, error) {
	out := slices.Clone(f.prepared)
	roots := make(map[damage.RootAction]bool)
	for _, r := range input.Releases {
		owner, ok := f.actors[r.ActorID]
		if !ok || !validID(r.SkillID) || r.SkillID == "basic" || (r.When != Signature && r.When != Secondary) {
			return nil, fmt.Errorf("invalid skill release")
		}
		root := damage.RootAction{Owner: owner.Slot, Kind: damage.Cast, Tick: f.tick, SkillID: r.SkillID, Ordinal: r.Ordinal}
		if roots[root] {
			return nil, fmt.Errorf("duplicate skill release")
		}
		roots[root] = true
		if owner.HP == 0 {
			continue
		}
		for _, b := range f.previous.catalog.owners[owner.HeroID] {
			if b.When != r.When {
				continue
			}
			e := f.previous.catalog.effects[b.Effect]
			for _, target := range f.releaseTargets(r, b, owner, e) {
				p, err := emit(damage.ActionKey{Root: root}, owner, target, r.SkillID, e, damage.ActionToken{Kind: damage.Binding, BindingID: b.ID}, "", 0)
				if err != nil {
					return nil, err
				}
				out = append(out, p)
			}
		}
	}
	directKeys := make(map[damage.ActionKey]bool)
	for _, a := range input.Direct {
		owner, ok := f.actors[a.SourceID]
		target, targetOK := f.actors[a.TargetID]
		if !ok || !targetOK || !validID(a.SkillID) {
			return nil, fmt.Errorf("invalid direct action actor/skill")
		}
		e := a.Effect
		if (e.ID == "basic") != (a.SkillID == "basic") {
			return nil, fmt.Errorf("reserved basic skill/effect pair mismatch")
		}
		// This narrow bridge doesn't accept authored modifier/DoT/dispel
		// definitions; they must execute through validated bindings.
		switch e.Op {
		case Damage, Heal, Shield, Control, Energy:
		default:
			return nil, fmt.Errorf("unsupported direct proposal")
		}
		if _, collision := f.previous.catalog.effects[e.ID]; collision {
			return nil, fmt.Errorf("direct effect collides with authored definition")
		}
		e.Selector = Selector{Which: AllAllies}
		if owner.Slot.Side != target.Slot.Side {
			e.Selector.Which = AllEnemies
		}
		if err := validateDefinition(e, nil, true); err != nil {
			return nil, err
		}
		root := damage.RootAction{Owner: owner.Slot, Kind: damage.Cast, Tick: f.tick, SkillID: a.SkillID, Ordinal: a.Ordinal}
		p, err := emit(damage.ActionKey{Root: root}, owner, target, a.SkillID, e, damage.ActionToken{Kind: damage.Direct}, "", 0)
		if err != nil {
			return nil, err
		}
		if directKeys[p.origin.Key] {
			return nil, fmt.Errorf("duplicate direct action")
		}
		directKeys[p.origin.Key] = true
		if owner.HP == 0 || target.HP == 0 {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

type EnergyContribution struct {
	Origin damage.Origin
	Points int64
}

type EnergyDelta struct {
	Stage         EnergyStage
	Intrinsic     []IntrinsicContribution
	Contributions []EnergyContribution
	ActorID       string
	Before, After int64
}
type TickResult struct {
	Tick                                               uint32
	StatusEvents                                       []StatusEvent
	Damage                                             damage.Result
	Energy                                             []EnergyDelta
	AppliedDispels, ScheduledDispels, CancelledDispels []DispelRecord
	Admitted                                           []Reaction
	Executed                                           []ReactionExecution
	Cancelled                                          []Reaction
	Terminal                                           bool
}

func sortStatusEvents(events []StatusEvent, actors map[string]Actor) {
	// All application semantics already settled. Sort only within a phase
	// when collecting map-produced events; presentation order is canonical.
	slices.SortStableFunc(events, func(a, b StatusEvent) int {
		return cmp.Or(cmp.Compare(a.Tick, b.Tick), statusOrder(a.Status, b.Status, actors), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Reason, b.Reason))
	})
}
func endBattle(actors map[string]Actor, t uint32) bool {
	if t == damage.MaxTick {
		return true
	}
	var alive [2]int
	for _, a := range actors {
		if a.HP > 0 {
			alive[a.Slot.Side]++
		}
	}
	return alive[0] == 0 || alive[1] == 0
}

// Resolve is atomic and side-order-independent. It applies one damage batch,
// one energy clamp per actor, admits the next queue as a whole, then returns
// a new state. A failed budget/depth/intent never returns a partial result.
func (f *Frame) Resolve(input Declarations) (*State, TickResult, error) {
	if f == nil || f.previous == nil {
		return nil, TickResult{}, fmt.Errorf("missing frame")
	}
	plans, err := f.advancePlans(input)
	if err != nil {
		return nil, TickResult{}, err
	}
	p, err := f.declarations(input)
	if err != nil {
		return nil, TickResult{}, err
	}
	next := &State{catalog: f.previous.catalog, identity: f.previous.identity, tick: f.tick + 1, actors: maps.Clone(f.actors), active: f.active, plans: plans}
	out := TickResult{Tick: f.tick, StatusEvents: slices.Clone(f.events), Executed: slices.Clone(f.executed)}
	for _, e := range f.boundaryEnergy {
		e.Intrinsic = slices.Clone(e.Intrinsic)
		out.Energy = append(out.Energy, e)
	}
	costs, err := f.paySignatures(next.actors, input.SignatureStarts)
	if err != nil {
		return nil, TickResult{}, err
	}
	out.Energy = append(out.Energy, costs...)
	for i := range out.Executed {
		out.Executed[i].Targets = slices.Clone(out.Executed[i].Targets)
	}
	hits := slices.Clone(f.periodic)
	var heals []damage.HealIntent
	energy := make(map[string][]EnergyContribution)
	out.AppliedDispels = slices.Clone(f.boundaryDispels)
	keys := make(map[damage.ActionKey]bool)
	for _, h := range hits {
		keys[h.Key] = true
	}
	for _, e := range p {
		o, d := e.origin, e.def
		if keys[o.Key] {
			return nil, TickResult{}, fmt.Errorf("duplicate emission key")
		}
		keys[o.Key] = true
		switch d.Op {
		case Damage:
			hits = append(hits, damage.DamageIntent{Origin: o, Channel: d.Channel, CoefficientBPS: d.CoefficientBPS})
		case Heal:
			heals = append(heals, damage.HealIntent{Origin: o, CoefficientBPS: d.CoefficientBPS})
		case Energy:
			energy[o.TargetID] = append(energy[o.TargetID], EnergyContribution{Origin: o, Points: d.Points})
		case Dispel:
			next.dispels = append(next.dispels, DispelRecord{Origin: o, Removes: d.Removes, AppliesAt: f.tick + 1})
		default:
			st, err := makeStatus(e, f.tick+1, f.damage)
			if err != nil {
				return nil, TickResult{}, err
			}
			next.pending = append(next.pending, st)
		}
	}
	out.Damage, err = damage.ResolveBatch(f.damage, hits, heals)
	if err != nil {
		return nil, TickResult{}, err
	}
	for _, delta := range out.Damage.Targets {
		a := next.actors[delta.TargetID]
		a.HP = delta.AfterHP
		next.actors[a.ID] = a
	}
	intrinsic := resolutionIntrinsic(out.Damage)
	targets := make(map[string]bool, len(energy)+len(intrinsic))
	for id := range energy {
		targets[id] = true
	}
	for id := range intrinsic {
		targets[id] = true
	}
	var settlement []EnergyDelta
	for id := range targets {
		contributions := energy[id]
		slices.SortFunc(contributions, func(a, b EnergyContribution) int {
			return effectRank(a.Origin, next.actors).Compare(effectRank(b.Origin, next.actors))
		})
		var points int64
		for _, c := range contributions {
			points += c.Points
		}
		for _, c := range intrinsic[id] {
			points += c.Points
		}
		a := next.actors[id]
		before := a.Energy
		a.Energy = min(EnergyCap, max(int64(0), a.Energy+points))
		next.actors[id] = a
		settlement = append(settlement, EnergyDelta{Stage: SettlementEnergy, ActorID: id, Before: before, After: a.Energy, Contributions: contributions, Intrinsic: intrinsic[id]})
	}
	slices.SortFunc(settlement, func(a, b EnergyDelta) int { return actorOrder(next.actors[a.ActorID], next.actors[b.ActorID]) })
	out.Energy = append(out.Energy, settlement...)
	var events []StatusEvent
	next.active, events = removeShields(f.tick, next.active, out.Damage.ConsumedShields, "depleted")
	out.StatusEvents = append(out.StatusEvents, events...)
	plan, err := next.catalog.qualify(f.tick, next.actors, out.Damage, f.previous.consumed, f.previous.total)
	if err != nil {
		return nil, TickResult{}, err
	}
	next.queue = slices.Clone(plan.items)
	next.total = plan.total
	next.consumed = plan.consumed
	out.Admitted = slices.Clone(plan.items)
	slices.SortFunc(next.pending, func(a, b Status) int { return statusOrder(a, b, next.actors) })
	slices.SortFunc(next.dispels, func(a, b DispelRecord) int {
		return cmp.Or(actorOrder(next.actors[a.Origin.TargetID], next.actors[b.Origin.TargetID]), effectRank(a.Origin, next.actors).Compare(effectRank(b.Origin, next.actors)))
	})
	out.ScheduledDispels = slices.Clone(next.dispels)
	next.terminal = endBattle(next.actors, f.tick)
	out.Terminal = next.terminal
	for id := range next.plans {
		if next.actors[id].HP == 0 {
			delete(next.plans, id)
		}
	}
	if next.terminal {
		next.plans = nil
		for _, st := range next.active {
			out.StatusEvents = append(out.StatusEvents, statusEvent(f.tick, "ended", "battle-end", st))
		}
		for _, st := range next.pending {
			out.StatusEvents = append(out.StatusEvents, statusEvent(f.tick, "rejected", "battle-end", st))
		}
		out.Cancelled = slices.Clone(next.queue)
		out.CancelledDispels = slices.Clone(next.dispels)
		out.ScheduledDispels = nil
		next.active, next.pending, next.queue, next.dispels = nil, nil, nil, nil
	}
	return next, out, nil
}
