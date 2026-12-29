package world

import (
	"fmt"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
)

func eventFor(kind ActionKind, actorID string, p *pendingCast) ActionEvent {
	return ActionEvent{Kind: kind, ActorID: actorID, SkillID: p.skillID, Ordinal: p.ordinal, Targets: slices.Clone(p.targets),
		Windup: p.windup, Recovery: p.recovery, ReleaseTick: p.release}
}
func startCast(u *unit, tick uint32, p *pendingCast) ActionEvent {
	u.ordinals[p.kind] = p.ordinal
	u.pending = p
	u.readyAction = p.release + p.recovery
	switch p.kind {
	case signatureCast:
		u.readySignature = tick + signatureCooldown
	case secondaryCast:
		u.readySecondary = tick + u.loadout.Secondary.Cooldown
	}
	return eventFor(Cast, u.loadout.Actor.ID, p)
}
func sortedTargets(ids []string, views []FighterView) []string {
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	out := make([]string, 0, len(ids))
	for _, v := range views {
		if wanted[v.Actor.ID] {
			out = append(out, v.Actor.ID)
		}
	}
	return out
}

// proposeCasts never observes an earlier actor's proposed movement or
// signature spend. The common frame is the post-regeneration snapshot.
func (s *State) proposeCasts(next *State, f *effects.Frame, actors []effects.Actor, views []FighterView, blocked occupied) (effects.Declarations, []ActionEvent, []moveProposal, error) {
	tick := f.Tick()
	var input effects.Declarations
	var casts []ActionEvent
	var moves []moveProposal
	for i, old := range s.units {
		u := &next.units[i]
		owner := views[i].Actor
		if owner.HP == 0 || old.pending != nil || tick < old.readyAction {
			continue
		}
		l := old.loadout
		if owner.Energy == effects.EnergyCap && !f.SignatureBlocked(owner.ID) && tick >= old.readySignature {
			targets := legacyTargets(owner, actors, l.Signature.Target)
			if len(targets) > 0 {
				sig := l.Signature
				ord := old.ordinals[signatureCast] + 1
				p := &pendingCast{kind: signatureCast, skillID: sig.ID, ordinal: ord, windup: uint32(sig.WindupTicks), recovery: uint32(sig.RecoveryTicks), release: tick + uint32(sig.WindupTicks), targets: sortedTargets(targets, views)}
				if old.authoredSignature {
					plan, err := f.PlanSkill(owner.ID, sig.ID, effects.Signature, ord, p.release, "")
					if err != nil {
						return effects.Declarations{}, nil, nil, err
					}
					if !slices.Equal(sortedTargets(plan.TargetIDs(), views), p.targets) {
						return effects.Declarations{}, nil, nil, fmt.Errorf("primary authored target plan differs from baseline")
					}
					p.plan = plan
					input.TargetPlans = append(input.TargetPlans, plan)
				}
				casts = append(casts, startCast(u, tick, p))
				input.SignatureStarts = append(input.SignatureStarts, effects.SignatureStart{ActorID: owner.ID, SkillID: sig.ID, Ordinal: ord, ReleaseTick: p.release})
				continue
			}
		}
		if second := l.Secondary; second != nil && tick >= old.readySecondary {
			locked := ""
			if choice := chooseTarget(views[i], views, blocked, false); choice.index >= 0 {
				locked = views[choice.index].Actor.ID
			}
			ord := old.ordinals[secondaryCast] + 1
			plan, err := f.PlanSkill(owner.ID, second.ID, effects.Secondary, ord, tick+second.Windup, locked)
			if err != nil {
				return effects.Declarations{}, nil, nil, err
			}
			if !plan.Empty() {
				p := &pendingCast{kind: secondaryCast, skillID: second.ID, ordinal: ord, windup: second.Windup, recovery: second.Recovery, release: tick + second.Windup,
					targets: sortedTargets(plan.TargetIDs(), views), plan: plan, lockedEnemy: locked}
				casts = append(casts, startCast(u, tick, p))
				input.TargetPlans = append(input.TargetPlans, plan)
				continue
			}
		}
		target := chooseTarget(views[i], views, blocked, true)
		if target.index < 0 {
			continue
		}
		if target.needsMove {
			if tick < old.readyMove {
				continue
			}
			u.readyMove = tick + moveInterval
			moves = append(moves, moveProposal{index: i, to: target.step})
			continue
		}
		windup := max(uint32(1), l.IntervalTicks/4)
		ord := old.ordinals[basicCast] + 1
		p := &pendingCast{kind: basicCast, skillID: "basic", ordinal: ord, windup: windup, recovery: l.IntervalTicks - windup, release: tick + windup, targets: []string{views[target.index].Actor.ID}}
		casts = append(casts, startCast(u, tick, p))
	}
	return input, casts, moves, nil
}

func (s *State) releaseCasts(next *State, tick uint32, views []FighterView, input *effects.Declarations) ([]ActionEvent, error) {
	byID := make(map[string]FighterView, len(views))
	for _, v := range views {
		byID[v.Actor.ID] = v
	}
	var out []ActionEvent
	for i, old := range s.units {
		p := old.pending
		if p == nil || p.release > tick {
			continue
		}
		if p.release < tick {
			return nil, fmt.Errorf("missed pending release")
		}
		next.units[i].pending = nil
		owner := views[i].Actor
		ev := eventFor(Release, owner.ID, p)
		if owner.HP == 0 {
			ev.Kind = Cancel
			ev.Reason = "source-ko"
			out = append(out, ev)
			continue
		}
		var live, lost []string
		reason := "target-ko"
		for _, id := range p.targets {
			target, ok := byID[id]
			if !ok {
				return nil, fmt.Errorf("unknown locked target")
			}
			if target.Actor.HP == 0 {
				lost = append(lost, id)
				continue
			}
			// Both release eligibility and declaration read the original
			// occupied-state snapshot. This tick's simultaneous moves become
			// visible next tick, never part-way through actor traversal.
			if p.kind == basicCast && distance(views[i].Position, target.Position) > reach(old.loadout.RangeBands) {
				reason = "out-of-range"
				lost = append(lost, id)
				continue
			}
			live = append(live, id)
		}
		if len(live) == 0 {
			ev.Kind = Cancel
			ev.Reason = reason
			out = append(out, ev)
			continue
		}
		ev.Targets = live
		ev.LostTargets = lost
		root := damage.RootAction{Owner: owner.Slot, Kind: damage.Cast, Tick: tick, SkillID: p.skillID, Ordinal: p.ordinal}
		ev.Root = &root
		switch p.kind {
		case basicCast:
			input.Direct = append(input.Direct, effects.DirectAction{SourceID: owner.ID, TargetID: live[0], SkillID: "basic", Ordinal: p.ordinal,
				Effect: effects.Definition{ID: "basic", Op: effects.Damage, Channel: damage.Physical, CoefficientBPS: damage.Basis}})
		case signatureCast:
			if old.authoredSignature {
				input.Releases = append(input.Releases, effects.SkillRelease{ActorID: owner.ID, SkillID: p.skillID, When: effects.Signature, Ordinal: p.ordinal, Plan: p.plan})
			} else {
				actions, err := legacyActions(owner, old.loadout.Signature, p.ordinal, live)
				if err != nil {
					return nil, err
				}
				input.Direct = append(input.Direct, actions...)
			}
		case secondaryCast:
			input.Releases = append(input.Releases, effects.SkillRelease{ActorID: owner.ID, SkillID: p.skillID, When: effects.Secondary, Ordinal: p.ordinal, Plan: p.plan, LockedEnemyID: p.lockedEnemy})
		default:
			return nil, fmt.Errorf("invalid pending skill")
		}
		out = append(out, ev)
	}
	return out, nil
}
func finish(actors []effects.Actor) (string, string) {
	var alive [2]int
	for _, a := range actors {
		if a.HP > 0 {
			alive[a.Slot.Side]++
		}
	}
	switch {
	case alive[0] > 0 && alive[1] == 0:
		return "attacker", "elimination"
	case alive[1] > 0 && alive[0] == 0:
		return "defender", "elimination"
	case alive[0] == 0 && alive[1] == 0:
		return "draw", "elimination"
	default:
		return "draw", "time_limit"
	}
}
func cancelOutstanding(next *State, actors []effects.Actor) []ActionEvent {
	dead := make(map[string]bool, len(actors))
	for _, a := range actors {
		dead[a.ID] = a.HP == 0
	}
	var out []ActionEvent
	for i := range next.units {
		u := &next.units[i]
		if u.pending == nil {
			continue
		}
		if !dead[u.loadout.Actor.ID] && !next.terminal {
			continue
		}
		ev := eventFor(Cancel, u.loadout.Actor.ID, u.pending)
		if dead[u.loadout.Actor.ID] {
			ev.Reason = "source-ko"
		} else if next.reason == "time_limit" {
			ev.Reason = "time-limit"
		} else {
			ev.Reason = "battle-end"
		}
		u.pending = nil
		out = append(out, ev)
	}
	return out
}

// Step returns a new immutable world or no partial result. Act once from a
// common occupied snapshot; arbitrate movement separately; resolve all due
// actions through accepted damage/effects; cancel outstanding casts at KO or
// terminal. Presentation order never determines the game outcome.
func (s *State) Step() (*State, TickResult, error) {
	if s == nil || s.life == nil || s.terminal {
		return nil, TickResult{}, fmt.Errorf("world is terminal")
	}
	f, err := s.life.BeginTick()
	if err != nil {
		return nil, TickResult{}, err
	}
	actors := f.Actors()
	views := s.views(actors)
	blocked := occupation(views)
	next := &State{units: s.units}
	input, casts, proposals, err := s.proposeCasts(next, f, actors, views, blocked)
	if err != nil {
		return nil, TickResult{}, err
	}
	out := TickResult{Tick: f.Tick()}
	winners := moveWinners(proposals, views)
	for i := range next.units {
		if pos, ok := winners[i]; ok {
			u := &next.units[i]
			from := u.pos
			u.pos = pos
			u.readyAction = f.Tick() + moveInterval
			out.Actions = append(out.Actions, ActionEvent{Kind: Move, ActorID: u.loadout.Actor.ID, From: from, To: pos})
		}
	}
	out.Actions = append(out.Actions, casts...)
	releases, err := s.releaseCasts(next, f.Tick(), views, &input)
	if err != nil {
		return nil, TickResult{}, err
	}
	out.Actions = append(out.Actions, releases...)
	next.life, out.Effects, err = f.Resolve(input)
	if err != nil {
		return nil, TickResult{}, err
	}
	next.terminal = next.life.Terminal()
	after := next.life.Actors()
	if next.terminal {
		next.outcome, next.reason = finish(after)
	}
	out.Actions = append(out.Actions, cancelOutstanding(next, after)...)
	return next, out, nil
}
