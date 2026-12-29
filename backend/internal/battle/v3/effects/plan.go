package effects

import (
	"fmt"
	"slices"
)

type plannedBinding struct {
	id      string
	targets []string
}

// Nonzero-size tokens provide local identity without retaining State/Frame
// ancestors. They never enter a deterministic action key or replay.
type frameIdentity struct{ _ byte }
type planIdentity struct{ _ byte }

// SkillTargetPlan is an opaque declaration-time target plan. It must be
// registered via Declarations.TargetPlans in the exact issuing frame. Only
// that accepted plan can release in a descendant state of the declaration.
// One plan per living actor is retained until release, loss of owner or end.
type SkillTargetPlan struct {
	catalog              *Catalog
	identity             *battleIdentity
	frame                *frameIdentity
	token                *planIdentity
	actorID, skillID     string
	when                 Trigger
	ordinal, releaseTick uint32
	bindings             []plannedBinding
	targets              []string
}

func (p SkillTargetPlan) TargetIDs() []string { return slices.Clone(p.targets) }
func (p SkillTargetPlan) Empty() bool         { return len(p.targets) == 0 }

func (f *Frame) PlanSkill(actorID, skillID string, when Trigger, ordinal, releaseTick uint32, lockedEnemyID string) (SkillTargetPlan, error) {
	owner, ok := f.actors[actorID]
	if !ok || owner.HP == 0 || !validID(skillID) || skillID == "basic" || (when != Signature && when != Secondary) || ordinal == 0 ||
		releaseTick <= f.tick || releaseTick-f.tick > 120 {
		return SkillTargetPlan{}, fmt.Errorf("invalid skill target declaration")
	}
	p := SkillTargetPlan{catalog: f.previous.catalog, identity: f.previous.identity, frame: f.planFrame, token: &planIdentity{}, actorID: actorID, skillID: skillID, when: when, ordinal: ordinal, releaseTick: releaseTick}
	seen := make(map[string]bool)
	for _, b := range p.catalog.owners[owner.HeroID] {
		if b.When != when {
			continue
		}
		e := p.catalog.effects[b.Effect]
		plan := plannedBinding{id: b.ID}
		for _, target := range selectTargets(f.actors, owner, e.Selector, lockedEnemyID) {
			plan.targets = append(plan.targets, target.ID)
			seen[target.ID] = true
		}
		p.bindings = append(p.bindings, plan)
	}
	for _, a := range orderedActors(f.actors) {
		if seen[a.ID] {
			p.targets = append(p.targets, a.ID)
		}
	}
	return p, nil
}
func (f *Frame) validatePlan(r SkillRelease) error {
	p := r.Plan
	registered, exists := f.previous.plans[r.ActorID]
	if p.token == nil {
		// Immediate, already-authorized lifecycle emissions remain available
		// to trusted callers; they cannot bypass a scheduled cast.
		if exists {
			return fmt.Errorf("scheduled skill requires its accepted target plan")
		}
		return nil
	}
	if !exists || p.token != registered.token || p.catalog != f.previous.catalog || p.identity != f.previous.identity ||
		p.actorID != r.ActorID || p.skillID != r.SkillID || p.when != r.When || p.ordinal != r.Ordinal || p.releaseTick != f.tick {
		return fmt.Errorf("skill target plan does not match accepted declaration")
	}
	return nil
}

// advancePlans validates the declaration history before any HP or energy
// writes. The registry is bounded by actor count, not elapsed ticks. Only
// the exact frame can register a newly minted plan; siblings of a resolved
// declaration inherit that same accepted plan, but divergent branches that
// never accepted it (or accepted another) cannot release it.
func (f *Frame) advancePlans(input Declarations) (map[string]SkillTargetPlan, error) {
	old := f.previous.plans
	for _, r := range input.Releases {
		if err := f.validatePlan(r); err != nil {
			return nil, err
		}
	}
	if len(old) == 0 && len(input.TargetPlans) == 0 {
		return nil, nil
	}
	next := make(map[string]SkillTargetPlan, len(f.actors))
	for id, p := range old {
		if p.releaseTick < f.tick {
			return nil, fmt.Errorf("missed target plan release")
		}
		if p.releaseTick > f.tick {
			next[id] = p
			continue
		}
		// A due cast may cancel automatically when the owner or every
		// declared target has fallen. A living, valid cast cannot disappear.
		if f.actors[id].HP == 0 {
			continue
		}
		valid := false
		for _, t := range p.targets {
			if f.actors[t].HP > 0 {
				valid = true
				break
			}
		}
		if !valid {
			continue
		}
		released := false
		for _, r := range input.Releases {
			if r.Plan.token == p.token {
				released = true
				break
			}
		}
		if !released {
			return nil, fmt.Errorf("missing due skill target plan release")
		}
	}
	for _, p := range input.TargetPlans {
		if p.frame == nil || p.frame != f.planFrame || p.token == nil || p.catalog != f.previous.catalog ||
			p.identity != f.previous.identity || p.Empty() {
			return nil, fmt.Errorf("invalid target plan declaration")
		}
		if _, exists := old[p.actorID]; exists {
			return nil, fmt.Errorf("actor already has a pending target plan")
		}
		if _, exists := next[p.actorID]; exists {
			return nil, fmt.Errorf("duplicate target plan declaration")
		}
		for _, r := range input.Releases {
			if r.ActorID == p.actorID {
				return nil, fmt.Errorf("actor cannot start and release a target plan in the same tick")
			}
		}
		if p.when == Signature {
			paid := false
			for _, start := range input.SignatureStarts {
				if start.ActorID == p.actorID && start.SkillID == p.skillID && start.Ordinal == p.ordinal && start.ReleaseTick == p.releaseTick {
					paid = true
					break
				}
			}
			if !paid {
				return nil, fmt.Errorf("signature target plan requires matching signature start")
			}
		}
		next[p.actorID] = p
	}
	return next, nil
}
func (f *Frame) releaseTargets(r SkillRelease, b Binding, owner Actor, e Definition) []Actor {
	if r.Plan.token == nil {
		return selectTargets(f.actors, owner, e.Selector, r.LockedEnemyID)
	}
	var targets []Actor
	for _, p := range r.Plan.bindings {
		if p.id != b.ID {
			continue
		}
		for _, id := range p.targets {
			if a, ok := f.actors[id]; ok && a.HP > 0 {
				targets = append(targets, a)
			}
		}
		break
	}
	return targets
}

// TriggeredDefinitions is detached read-only metadata for the trusted
// world adapter to establish exact legacy-signature equivalence and
// secondary schedule eligibility. It cannot mutate the compiled catalogue.
func (c *Catalog) TriggeredDefinitions(heroID string, when Trigger) []Definition {
	var out []Definition
	for _, b := range c.owners[heroID] {
		if b.When == when {
			out = append(out, c.effects[b.Effect])
		}
	}
	return out
}

// HasDefinition reports a known authored effect ID without exposing maps.
func (c *Catalog) HasDefinition(id string) bool { _, ok := c.effects[id]; return ok }
