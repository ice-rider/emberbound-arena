// Package trial constructs trusted guest battle inputs from a curated catalog.
// The guest endpoint has no account, inventory or reward side effects.
package trial

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
)

const TeamSize = 5

var (
	ErrFormation = errors.New("invalid formation")
	ErrHero      = errors.New("unknown hero")
	ErrEncounter = errors.New("unknown encounter")
)

type Pick struct {
	Slot   int    `json:"slot"`
	HeroID string `json:"heroId"`
}

type Selection struct {
	EncounterID string `json:"encounterId"`
	Formation   []Pick `json:"formation"`
}

// Catalog is read-only. An encounter's defenders are loaded at process startup,
// not from the browser. The adapter verifies its immutable version on load.
type Catalog interface {
	HasHero(string) bool
	Defenders(string) ([TeamSize]Pick, bool)
}

type Input struct {
	BattleID, Seed, EncounterID string
	Attackers, Defenders        [TeamSize]Pick
}

type Simulator[R any] interface {
	Simulate(context.Context, Input) (R, error)
}

type Service[R any] struct {
	Catalog Catalog
	Entropy io.Reader
	Engine  Simulator[R]
}

func (s Service[R]) Start(ctx context.Context, req Selection) (R, error) {
	var zero R
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	defenders, ok := s.Catalog.Defenders(req.EncounterID)
	if !ok {
		return zero, ErrEncounter
	}
	attackers, err := CanonicalTeam(req.Formation, s.Catalog.HasHero)
	if err != nil {
		return zero, err
	}
	// Independent ID and seed; the public replay must never reveal the seed.
	var entropy [24]byte
	if _, err := io.ReadFull(s.Entropy, entropy[:]); err != nil {
		return zero, err
	}
	return s.Engine.Simulate(ctx, Input{
		BattleID: "b-" + hex.EncodeToString(entropy[:16]), Seed: hex.EncodeToString(entropy[16:]),
		EncounterID: req.EncounterID, Attackers: attackers, Defenders: defenders,
	})
}

// CanonicalTeam validates the entire selection before simulation and orders it
// by slot so wire array order can never alter initiative or tie breaks.
func CanonicalTeam(picks []Pick, hasHero func(string) bool) ([TeamSize]Pick, error) {
	var team [TeamSize]Pick
	if len(picks) != TeamSize {
		return team, ErrFormation
	}
	seen := make(map[string]bool, TeamSize)
	for _, p := range picks {
		if p.Slot < 1 || p.Slot > TeamSize || team[p.Slot-1].Slot != 0 || seen[p.HeroID] {
			return [TeamSize]Pick{}, ErrFormation
		}
		if !hasHero(p.HeroID) {
			return [TeamSize]Pick{}, ErrHero
		}
		team[p.Slot-1] = p
		seen[p.HeroID] = true
	}
	return team, nil
}
