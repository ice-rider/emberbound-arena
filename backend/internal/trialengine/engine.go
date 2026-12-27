// Package trialengine adapts the trusted trial input and catalog to the pure battle engine.
package trialengine

import (
	"context"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

type Engine struct{ Catalog trialcatalog.Catalog }

func (e Engine) Simulate(ctx context.Context, in trial.Input) (battle.ResultV2, error) {
	if err := ctx.Err(); err != nil {
		return battle.ResultV2{}, err
	}
	refs := battle.Refs{Rules: battle.RulesVersionV2, Catalog: trialcatalog.Version, Snapshot: "s-" + in.BattleID}
	fighters := make([]battle.SkillLoadout, 0, 2*trial.TeamSize)
	for i, team := range [2][trial.TeamSize]trial.Pick{in.Attackers, in.Defenders} {
		side, prefix := battle.Attacker, "a"
		if i == 1 {
			side, prefix = battle.Defender, "d"
		}
		for _, pick := range team {
			h, ok := e.Catalog.Hero(pick.HeroID)
			if !ok {
				return battle.ResultV2{}, trial.ErrHero
			}
			fighters = append(fighters, battle.SkillLoadout{
				Loadout:   battle.Loadout{Fighter: battle.Fighter{ID: prefix + "." + h.HeroID, Side: side, Slot: uint8(pick.Slot)}, HeroID: h.HeroID, Role: h.Role, Stats: battle.Stats(h.BaseStats)},
				Signature: battle.Signature(h.Signature),
			})
		}
	}
	result, err := battle.SimulateV2(battle.Request{Refs: refs, Seed: in.Seed}, refs, fighters, in.BattleID)
	if err != nil {
		return battle.ResultV2{}, err
	}
	if err := ctx.Err(); err != nil {
		return battle.ResultV2{}, err
	}
	return result, nil
}
