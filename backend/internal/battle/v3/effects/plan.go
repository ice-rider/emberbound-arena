package effects

import (
	"fmt"
	"slices"
)

type plannedBinding struct {
	id      string
	targets []string
}

// SkillTargetPlan is an opaque declaration-time target plan. The stored
// target lists cannot be edited by an outside caller, and the release must
// match the same authoritative catalogue, actor, skill, ordinal and due tick.
type SkillTargetPlan struct {
	catalog              *Catalog
	identity             *battleIdentity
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
	p := SkillTargetPlan{catalog: f.previous.catalog, identity: f.previous.identity, actorID: actorID, skillID: skillID, when: when, ordinal: ordinal, releaseTick: releaseTick}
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
	if p.catalog == nil {
		return nil
	} // pre-resolved immediate lifecycle-only caller
	if p.catalog != f.previous.catalog || p.identity == nil || p.identity != f.previous.identity || p.actorID != r.ActorID || p.skillID != r.SkillID || p.when != r.When ||
		p.ordinal != r.Ordinal || p.releaseTick != f.tick {
		return fmt.Errorf("skill target plan does not match release")
	}
	return nil
}
func (f *Frame) releaseTargets(r SkillRelease, b Binding, owner Actor, e Definition) []Actor {
	if r.Plan.catalog == nil {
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
