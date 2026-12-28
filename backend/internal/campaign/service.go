package campaign

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

var ErrNode = errors.New("unknown campaign node")
var ErrLocked = errors.New("campaign node is locked")

type State struct {
	Levels map[string]int
	Clears map[string]bool
}
type Selection struct {
	NodeID    string       `json:"nodeId"`
	Formation []trial.Pick `json:"formation"`
}
type Result struct {
	NodeID       string          `json:"nodeId"`
	FirstClear   bool            `json:"firstClear"`
	CoinsGranted int64           `json:"coinsGranted"`
	Battle       battle.ResultV2 `json:"battle"`
}
type Receipt struct {
	Owner    string `json:"owner"`
	BattleID string `json:"battleId"`
}
type Tx interface {
	State(context.Context, string) (State, error)
	Clear(context.Context, string, Node) (bool, error)
	Loadouts(context.Context) (map[string]equipment.Loadout, error)
	Archive(context.Context, string, json.RawMessage, Snapshot) (Receipt, error)
}
type Reader interface {
	State(context.Context, string, string) (State, error)
	Replay(context.Context, Receipt) (json.RawMessage, error)
}
type Engine interface {
	Campaign(context.Context, trial.Input, map[string]Owned) (battle.ResultV2, Snapshot, error)
}
type Service struct {
	Catalog Catalog
	HasHero func(string) bool
	Engine  Engine
	Reader  Reader
	Ledger  ledger.Service[Tx]
}

func (s Service) Battle(ctx context.Context, token, key string, req Selection) (json.RawMessage, error) {
	team, err := trial.CanonicalTeam(req.Formation, s.HasHero)
	if err != nil {
		return nil, err
	}
	if !ledger.ValidLabel(req.NodeID, 128) {
		return nil, ErrNode
	}
	req.Formation = team[:]
	c, err := ledger.NewCommand(key, "campaign.battle", 1, req)
	if err != nil {
		return nil, err
	}
	var fresh json.RawMessage
	record, err := s.Ledger.Execute(ctx, token, c, func(ctx context.Context, tx ledger.Tx[Tx]) (json.RawMessage, error) {
		n, ok := s.Catalog.node(req.NodeID)
		if !ok {
			return nil, ErrNode
		}
		p := tx.Ports()
		version := s.Catalog.CampaignVersion
		state, err := p.State(ctx, version)
		if err != nil {
			return nil, err
		}
		if status(n, state) == "locked" {
			return nil, ErrLocked
		}
		loads, err := p.Loadouts(ctx)
		if err != nil {
			return nil, err
		}
		owned := make(map[string]Owned, len(team))
		for _, pick := range team {
			level, ok := state.Levels[pick.HeroID]
			if !ok {
				return nil, trial.ErrHero
			}
			gear, exists := loads[pick.HeroID]
			if !exists {
				return nil, errors.New("missing authoritative loadout for owned hero")
			}
			owned[pick.HeroID] = Owned{Level: level, Loadout: gear}
		}
		var nonce [16]byte
		if _, err = rand.Read(nonce[:]); err != nil {
			return nil, err
		}
		replay, snapshot, err := s.Engine.Campaign(ctx, trial.Input{BattleID: "b-" + hex.EncodeToString(nonce[:]), Seed: n.Seed, EncounterID: n.ID, Attackers: team, Defenders: n.Defenders}, owned)
		if err != nil {
			return nil, err
		}
		result := Result{NodeID: n.ID, Battle: replay}
		if replay.Outcome == "attacker_win" {
			first, err := p.Clear(ctx, version, n)
			if err != nil {
				return nil, err
			}
			if first {
				if _, err = tx.Post(ctx, ledger.Coins, n.FirstClearCoins, "campaign.first-clear:"+n.ID); err != nil {
					return nil, err
				}
				result.FirstClear = true
				result.CoinsGranted = n.FirstClearCoins
			}
		}
		fresh, err = json.Marshal(result)
		if err != nil {
			return nil, err
		}
		receipt, err := p.Archive(ctx, replay.BattleID, fresh, snapshot)
		if err != nil {
			return nil, err
		}
		return json.Marshal(receipt)
	})
	if err != nil {
		return nil, err
	}
	// Return only after ledger commit, never on rollback.
	if fresh != nil {
		return fresh, nil
	}
	var receipt Receipt
	if err = json.Unmarshal(record, &receipt); err != nil {
		return nil, err
	}
	// Ledger released this immutable internal receipt only after authenticating the same profile.
	return s.Reader.Replay(ctx, receipt)
}
