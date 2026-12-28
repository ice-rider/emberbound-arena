package trial

import (
	"context"
	"encoding/hex"
	"io"
)

const Wave2Encounter = "wave2-training"

type MatchSelection struct {
	Attackers []Pick `json:"attackers"`
	Defenders []Pick `json:"defenders"`
}

// MatchService owns no persistence port. Even invalid/expired guest cookies
// cannot give its hypothetical combat a durable effect.
type MatchService[R any] struct {
	Catalog interface{ HasHero(string) bool }
	Entropy io.Reader
	Engine  Simulator[R]
}

func (s MatchService[R]) Start(ctx context.Context, req MatchSelection) (R, error) {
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
	if _, err = io.ReadFull(s.Entropy, entropy[:]); err != nil {
		return zero, err
	}
	return s.Engine.Simulate(ctx, Input{BattleID: "b-" + hex.EncodeToString(entropy[:16]), Seed: hex.EncodeToString(entropy[16:]), EncounterID: Wave2Encounter, Attackers: attackers, Defenders: defenders})
}
