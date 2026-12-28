package trialengine

import (
	"context"
	"errors"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

// Wave2Engine is deliberately separate from Engine.Campaign and owner practice.
// Every selected hero always uses immutable authored L1 stats and no gear.
type Wave2Engine struct{ Catalog trialcatalog.Catalog }

func (e Wave2Engine) Simulate(ctx context.Context, in trial.Input) (battle.ResultV2, error) {
	if !e.Catalog.HasWave2() || in.EncounterID != trial.Wave2Encounter {
		return battle.ResultV2{}, errors.New("isolated wave2 catalog required")
	}
	if err := ctx.Err(); err != nil {
		return battle.ResultV2{}, err
	}
	fighters, err := (Engine{Catalog: e.Catalog}).prepare(in, nil)
	if err != nil {
		return battle.ResultV2{}, err
	}
	refs := battle.Refs{Rules: battle.RulesVersionV2, Catalog: trialcatalog.ExtendedWave2Version, Snapshot: "s-" + in.BattleID}
	replay, err := battle.SimulateV2(battle.Request{Refs: refs, Seed: in.Seed}, refs, fighters, in.BattleID)
	if err != nil {
		return battle.ResultV2{}, err
	}
	if err = ctx.Err(); err != nil {
		return battle.ResultV2{}, err
	}
	return replay, nil
}
