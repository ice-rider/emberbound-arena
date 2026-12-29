package trial

import (
	"context"
	"encoding/hex"
	"io"
)

// EffectsEncounter is a separate reward-free training route. It is not a
// campaign node, a player-owned practice context, or the older wave2 rules.
const EffectsEncounter = "effects-training-v3"

// EffectsTrainingService owns only the trusted roster, entropy and simulation
// port. No account, auth, inventory, persistence or reward service is reachable.
// The assembler must supply the allowed versioned training slice, not all
// heroes understood by the broader campaign/catalogue.
type EffectsTrainingService[R any] struct {
	Catalog interface{ HasHero(string) bool }
	Entropy io.Reader
	Engine  Simulator[R]
}

func (s EffectsTrainingService[R]) Start(ctx context.Context, req MatchSelection) (R, error) {
	var zero R
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	attackers, err := CanonicalTeam(req.Attackers, s.Catalog.HasHero)
	if err != nil {
		return zero, err
	}
	defenders, err := CanonicalTeam(req.Defenders, s.Catalog.HasHero)
	if err != nil {
		return zero, err
	}
	var entropy [24]byte
	if _, err := io.ReadFull(s.Entropy, entropy[:]); err != nil {
		return zero, err
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return s.Engine.Simulate(ctx, Input{
		BattleID:    "b-" + hex.EncodeToString(entropy[:16]),
		Seed:        hex.EncodeToString(entropy[16:]),
		EncounterID: EffectsEncounter,
		Attackers:   attackers, Defenders: defenders,
	})
}
