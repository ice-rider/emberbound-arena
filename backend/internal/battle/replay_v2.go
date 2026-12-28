package battle

import (
	"cmp"
	"fmt"
	"slices"
)

const RulesVersionV2 = "classic-skills-v2"
const (
	energyCap              = 100
	skillCooldown   uint32 = 80
	shieldDuration  uint32 = 100
	controlDuration uint32 = 20
)

// Signature is server-resolved catalog data; these inputs never travel in a replay.
type Signature struct {
	ID            string `json:"id"`
	Effect        string `json:"effect"`
	Target        string `json:"target"`
	AttackBps     int    `json:"attackBps"`
	EnergyPoints  int    `json:"energyPoints"`
	WindupTicks   int    `json:"windupTicks"`
	RecoveryTicks int    `json:"recoveryTicks"`
}
type SkillLoadout struct {
	Loadout
	Signature Signature
}

type InitialV2 struct {
	FighterID string   `json:"fighterId"`
	Side      string   `json:"side"`
	Slot      uint8    `json:"slot"`
	HeroID    string   `json:"heroId"`
	MaxHP     int      `json:"maxHp"`
	HP        int      `json:"hp"`
	MaxEnergy int      `json:"maxEnergy"`
	Energy    int      `json:"energy"`
	Position  Position `json:"position"`
}

// EventV2 is the public, flat tagged union. Nullable scalar fields distinguish
// absent from zero (empty energy and fully consumed shield are real values).
type EventV2 struct {
	Kind          string    `json:"kind"`
	Seq           int       `json:"seq"`
	Tick          uint32    `json:"tick"`
	Actor         string    `json:"actor,omitempty"`
	Target        string    `json:"target,omitempty"`
	Skill         string    `json:"skill,omitempty"`
	Targets       []string  `json:"targets,omitempty"`
	WindupTicks   uint32    `json:"windupTicks,omitempty"`
	RecoveryTicks uint32    `json:"recoveryTicks,omitempty"`
	Amount        int       `json:"amount,omitempty"`
	Value         *int      `json:"value,omitempty"`
	From          *Position `json:"from,omitempty"`
	To            *Position `json:"to,omitempty"`
	Effect        string    `json:"effect,omitempty"`
	UntilTick     uint32    `json:"untilTick,omitempty"`
	Reason        string    `json:"reason,omitempty"`
	Remaining     *int      `json:"remaining,omitempty"`
}

type ResultV2 struct {
	ContractVersion string      `json:"contractVersion"`
	BattleID        string      `json:"battleId"`
	RulesVersion    string      `json:"rulesVersion"`
	CatalogVersion  string      `json:"catalogVersion"`
	SnapshotID      string      `json:"snapshotId"`
	TickMS          int         `json:"tickMs"`
	EndTick         uint32      `json:"endTick"`
	InitialFighters []InitialV2 `json:"initialFighters"`
	Events          []EventV2   `json:"events"`
	Outcome         string      `json:"outcome"`
	Reason          string      `json:"reason"`
}

func (s Signature) valid() bool {
	if !validID.MatchString(s.ID) || s.ID == "basic" || s.WindupTicks < 1 || s.WindupTicks > 120 || s.RecoveryTicks < 1 || s.RecoveryTicks > 120 {
		return false
	}
	switch s.Effect {
	case "physical", "arcane", "heal", "guard":
		if s.AttackBps < 1 || s.AttackBps > 100000 || s.EnergyPoints != 0 {
			return false
		}
	case "drain", "energize":
		if s.EnergyPoints < 1 || s.EnergyPoints > energyCap || s.AttackBps != 0 {
			return false
		}
	default:
		return false
	}
	// No arbitrary combinations such as damaging one's own line.
	switch s.Target {
	case "front-ally":
		return s.Effect == "guard"
	case "single-ally-rear", "wounded-ally", "own-front-row":
		return s.Effect == "guard" || s.Effect == "heal"
	case "opposite-rear":
		return s.Effect == "physical" || s.Effect == "drain" || s.Effect == "arcane"
	case "enemy-front-row":
		return s.Effect == "arcane" || s.Effect == "physical"
	case "enemy-front":
		return s.Effect == "arcane" || s.Effect == "physical" || s.Effect == "drain"
	case "weak-enemy":
		return s.Effect == "physical"
	case "ready-ally":
		return s.Effect == "energize"
	}
	return false
}

// SimulateV2 returns only the public replay. The seed, loadouts, scratch state
// and private entropy never enter ResultV2. Same reference set identifies all inputs.
func SimulateV2(in Request, refs Refs, loadouts []SkillLoadout, battleID string) (ResultV2, error) {
	if !validID.MatchString(battleID) || len(loadouts) != 2*teamSize {
		return ResultV2{}, fmt.Errorf("battle: invalid battle ID or roster")
	}
	plain := make([]Loadout, len(loadouts))
	actors := make(map[string]*skillState, len(loadouts))
	for i, x := range loadouts {
		if !x.Signature.valid() {
			return ResultV2{}, fmt.Errorf("battle: invalid signature %q", x.Signature.ID)
		}
		plain[i] = x.Loadout
		actors[x.ID] = &skillState{signature: x.Signature}
	}
	base, snap, err := newCombatWorld(refs, plain)
	if err != nil {
		return ResultV2{}, err
	}
	w := &skillWorld{combatWorld: base, actors: actors}
	r := ResultV2{ContractVersion: "battle.v2", BattleID: battleID, RulesVersion: refs.Rules, CatalogVersion: refs.Catalog, SnapshotID: refs.Snapshot, TickMS: TickMS, Events: []EventV2{}}
	for _, u := range base.units {
		r.InitialFighters = append(r.InitialFighters, InitialV2{FighterID: u.ID, Side: []string{"attacker", "defender"}[u.Side], Slot: u.Slot, HeroID: u.HeroID, MaxHP: u.hp, HP: u.hp, MaxEnergy: energyCap, Position: u.pos})
	}
	slices.SortFunc(r.InitialFighters, func(a, b InitialV2) int { return cmp.Compare(a.FighterID, b.FighterID) })
	timeline, err := runVersion(RulesVersionV2, in, snap, w)
	if err != nil {
		return ResultV2{}, err
	}
	r.EndTick, r.Reason = timeline.EndTick, timeline.Reason
	for _, entry := range timeline.Events {
		ev := entry.Event
		ev.Tick, ev.Seq = entry.Tick, entry.Seq
		r.Events = append(r.Events, ev)
	}
	// Close active markers on a terminal frame even when an effect would outlive the fight.
	for _, init := range r.InitialFighters {
		for _, ev := range w.endAll(init.FighterID, "battle_end") {
			if len(r.Events) >= MaxEvents {
				return ResultV2{}, fmt.Errorf("battle: replay event limit exceeded")
			}
			ev.Tick, ev.Seq = r.EndTick, len(r.Events)
			r.Events = append(r.Events, ev)
		}
	}
	switch winner := w.outcome(); winner {
	case "attacker", "defender":
		r.Outcome = winner + "_win"
	default:
		r.Outcome = "draw"
	}
	return r, nil
}
