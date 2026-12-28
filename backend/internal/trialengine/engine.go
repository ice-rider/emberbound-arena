// Package trialengine adapts the trusted trial input and catalog to the pure battle engine.
package trialengine

import (
	"context"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

type Engine struct {
	Catalog   trialcatalog.Catalog
	Equipment equipment.Rules
}

func (e Engine) Simulate(ctx context.Context, in trial.Input) (battle.ResultV2, error) {
	if e.Catalog.HasWave2() {
		return battle.ResultV2{}, trial.ErrHero
	}
	// Training always resolves immutable catalog base stats. It never consults any account loadout.
	fighters, err := e.prepare(in, nil)
	if err != nil {
		return battle.ResultV2{}, err
	}
	return e.simulate(ctx, in, fighters)
}
func (e Engine) Campaign(ctx context.Context, in trial.Input, owned map[string]campaign.Owned) (battle.ResultV2, campaign.Snapshot, error) {
	if owned == nil || e.Catalog.HasWave2() {
		return battle.ResultV2{}, campaign.Snapshot{}, trial.ErrHero
	}
	fighters, err := e.prepare(in, owned)
	if err != nil {
		return battle.ResultV2{}, campaign.Snapshot{}, err
	}
	snapshot := campaign.Snapshot{Format: "campaign-input.v1", BattleID: in.BattleID, EncounterID: in.EncounterID, Seed: in.Seed,
		RulesVersion: battle.RulesVersionV2, ProgressionVersion: "progression.v1", EquipmentVersion: equipment.Version,
		CatalogVersions: []string{e.catalogVersion(fighters)}, Attackers: owned, Fighters: fighters}
	replay, err := e.simulate(ctx, in, fighters)
	if err != nil {
		return battle.ResultV2{}, campaign.Snapshot{}, err
	}
	return replay, snapshot, nil
}
func (e Engine) prepare(in trial.Input, owned map[string]campaign.Owned) ([]battle.SkillLoadout, error) {
	fighters := make([]battle.SkillLoadout, 0, 2*trial.TeamSize)
	for i, team := range [2][trial.TeamSize]trial.Pick{in.Attackers, in.Defenders} {
		side, prefix := battle.Attacker, "a"
		if i == 1 {
			side, prefix = battle.Defender, "d"
		}
		for _, pick := range team {
			h, ok := e.Catalog.Hero(pick.HeroID)
			if !ok {
				return nil, trial.ErrHero
			}
			stats := battle.Stats(h.BaseStats)
			if owned != nil && side == battle.Attacker {
				src, exists := owned[h.HeroID]
				if !exists {
					return nil, trial.ErrHero
				}
				var err error
				stats, err = e.Equipment.Project(stats, h.Role, src.Level, src.Loadout)
				if err != nil {
					return nil, err
				}
			}
			fighters = append(fighters, battle.SkillLoadout{Loadout: battle.Loadout{Fighter: battle.Fighter{ID: prefix + "." + h.HeroID, Side: side, Slot: uint8(pick.Slot)}, HeroID: h.HeroID, Role: h.Role, Stats: stats}, Signature: battle.Signature(h.Signature)})
		}
	}
	return fighters, nil
}
func (e Engine) catalogVersion(fighters []battle.SkillLoadout) string {
	for _, f := range fighters {
		if e.Catalog.IsRecruit(f.HeroID) {
			return trialcatalog.ExtendedVersion
		}
	}
	return trialcatalog.Version
}
func (e Engine) simulate(ctx context.Context, in trial.Input, fighters []battle.SkillLoadout) (battle.ResultV2, error) {
	if err := ctx.Err(); err != nil {
		return battle.ResultV2{}, err
	}
	refs := battle.Refs{Rules: battle.RulesVersionV2, Catalog: e.catalogVersion(fighters), Snapshot: "s-" + in.BattleID}
	replay, err := battle.SimulateV2(battle.Request{Refs: refs, Seed: in.Seed}, refs, fighters, in.BattleID)
	if err != nil {
		return battle.ResultV2{}, err
	}
	if err = ctx.Err(); err != nil {
		return battle.ResultV2{}, err
	}
	return replay, nil
}
