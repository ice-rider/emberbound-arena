// Package practice owns non-economic sparring slots. The only persisted commands here
// change a training assignment or archive an immutable practice replay.
package practice

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const Capacity = 2
const Version = "practice.v1"

var ErrSlot = errors.New("training slot outside capacity")
var ErrDuplicate = errors.New("hero occupies another training slot")
var ErrStale = errors.New("training preview has changed")

type State struct {
	Revision int64
	Slots    [Capacity]string
	Owned    map[string]campaign.Owned
}
type Hero struct {
	ID           string       `json:"heroId"`
	Permanent    int          `json:"permanentLevel"`
	Effective    int          `json:"effectiveLevel"`
	Rank         int          `json:"rank"`
	GearRevision int64        `json:"equipmentRevision"`
	Stats        battle.Stats `json:"stats"`
}
type View struct {
	Version  string           `json:"rulesVersion"`
	Revision int64            `json:"revision"`
	Quote    string           `json:"quote"`
	Slots    [Capacity]string `json:"slots"`
	Heroes   []Hero           `json:"heroes"`
}
type Change struct {
	Slot  int    `json:"slot"`
	Hero  string `json:"heroId"`
	Quote string `json:"quote"`
}
type Request struct {
	Quote     string       `json:"quote"`
	Encounter string       `json:"encounterId"`
	Formation []trial.Pick `json:"formation"`
}
type Result struct {
	Mode      string          `json:"mode"`
	Quote     string          `json:"quote"`
	Encounter string          `json:"encounterId"`
	Attackers []Hero          `json:"attackers"`
	Battle    battle.ResultV2 `json:"battle"`
}
type Reader interface {
	Read(context.Context, string) (State, error)
	Replay(context.Context, campaign.Receipt) (json.RawMessage, error)
}
type Write interface {
	State(context.Context) (State, error)
	Assign(context.Context, int, string) error
	Archive(context.Context, string, json.RawMessage) (campaign.Receipt, error)
}
type Service struct {
	Auth     ledger.Auth
	Reader   Reader
	Commands ledger.Service[Write]
	Project  func(string, campaign.Owned) (battle.Stats, error)
	Catalog  trial.Catalog
	Engine   campaign.Engine
}

func (s Service) preview(state State) (View, map[string]campaign.Owned, error) {
	v := View{Version: Version, Revision: state.Revision, Slots: state.Slots, Heroes: []Hero{}}
	highest := 1
	ids := make([]string, 0, len(state.Owned))
	for id, h := range state.Owned {
		highest = max(highest, h.Level)
		ids = append(ids, id)
	}
	sort.Strings(ids)
	owned := make(map[string]campaign.Owned, len(ids))
	for _, id := range ids {
		h := state.Owned[id]
		permanent := h.Level
		for _, assigned := range state.Slots {
			if assigned == id {
				h.Level = highest
			}
		}
		stats, err := s.Project(id, h)
		if err != nil {
			return View{}, nil, err
		}
		v.Heroes = append(v.Heroes, Hero{ID: id, Permanent: permanent, Effective: h.Level, Rank: h.Loadout.Rank, GearRevision: h.Loadout.Revision, Stats: stats})
		owned[id] = h
	}
	encoded, err := json.Marshal(v)
	if err != nil {
		return View{}, nil, err
	}
	digest := sha256.Sum256(encoded)
	v.Quote = hex.EncodeToString(digest[:])
	return v, owned, nil
}
func (s Service) Read(ctx context.Context, token string) (View, error) {
	p, err := s.Auth.Authenticate(ctx, token)
	if err != nil {
		return View{}, err
	}
	state, err := s.Reader.Read(ctx, p.ID)
	if err != nil {
		return View{}, err
	}
	v, _, err := s.preview(state)
	return v, err
}
func (s Service) Assign(ctx context.Context, token, key string, r Change) (json.RawMessage, error) {
	c, err := ledger.NewCommand(key, "practice.slot", 1, r)
	if err != nil {
		return nil, err
	}
	return s.Commands.Execute(ctx, token, c, func(ctx context.Context, tx ledger.Tx[Write]) (json.RawMessage, error) {
		if r.Slot < 1 || r.Slot > Capacity {
			return nil, ErrSlot
		}
		p := tx.Ports()
		state, err := p.State(ctx)
		if err != nil {
			return nil, err
		}
		v, _, err := s.preview(state)
		if err != nil {
			return nil, err
		}
		if v.Quote != r.Quote {
			return nil, ErrStale
		}
		if r.Hero != "" {
			if _, ok := state.Owned[r.Hero]; !ok {
				return nil, trial.ErrHero
			}
			for i, id := range state.Slots {
				if i != r.Slot-1 && id == r.Hero {
					return nil, ErrDuplicate
				}
			}
		}
		if state.Slots[r.Slot-1] != r.Hero {
			if err = p.Assign(ctx, r.Slot, r.Hero); err != nil {
				return nil, err
			}
			state.Slots[r.Slot-1] = r.Hero
			state.Revision++
			v, _, err = s.preview(state)
			if err != nil {
				return nil, err
			}
		}
		return json.Marshal(v)
	})
}
func (s Service) Battle(ctx context.Context, token, key string, r Request) (json.RawMessage, error) {
	team, err := trial.CanonicalTeam(r.Formation, s.Catalog.HasHero)
	if err != nil {
		return nil, err
	}
	r.Formation = team[:]
	c, err := ledger.NewCommand(key, "practice.battle", 1, r)
	if err != nil {
		return nil, err
	}
	var fresh json.RawMessage
	record, err := s.Commands.Execute(ctx, token, c, func(ctx context.Context, tx ledger.Tx[Write]) (json.RawMessage, error) {
		defs, ok := s.Catalog.Defenders(r.Encounter)
		if !ok {
			return nil, trial.ErrEncounter
		}
		p := tx.Ports()
		state, err := p.State(ctx)
		if err != nil {
			return nil, err
		}
		v, owned, err := s.preview(state)
		if err != nil {
			return nil, err
		}
		if v.Quote != r.Quote {
			return nil, ErrStale
		}
		selected := make(map[string]campaign.Owned, trial.TeamSize)
		stats := make([]Hero, 0, trial.TeamSize)
		for _, pick := range team {
			h, ok := owned[pick.HeroID]
			if !ok {
				return nil, trial.ErrHero
			}
			selected[pick.HeroID] = h
			for _, row := range v.Heroes {
				if row.ID == pick.HeroID {
					stats = append(stats, row)
					break
				}
			}
		}
		var entropy [24]byte
		if _, err = rand.Read(entropy[:]); err != nil {
			return nil, err
		}
		in := trial.Input{BattleID: "b-" + hex.EncodeToString(entropy[:16]), Seed: hex.EncodeToString(entropy[16:]), EncounterID: r.Encounter, Attackers: team, Defenders: defs}
		replay, snapshot, err := s.Engine.Campaign(ctx, in, selected)
		if err != nil {
			return nil, err
		}
		// Fail closed on a preview/engine projection regression rather than publish misleading stats.
		if len(snapshot.Fighters) != 2*trial.TeamSize {
			return nil, errors.New("invalid practice snapshot")
		}
		for i, h := range stats {
			f := snapshot.Fighters[i]
			if f.HeroID != h.ID || f.Stats != h.Stats {
				return nil, errors.New("practice preview diverged from engine")
			}
		}
		fresh, err = json.Marshal(Result{Mode: Version, Quote: v.Quote, Encounter: r.Encounter, Attackers: stats, Battle: replay})
		if err != nil {
			return nil, err
		}
		receipt, err := p.Archive(ctx, replay.BattleID, fresh)
		if err != nil {
			return nil, err
		}
		return json.Marshal(receipt)
	})
	if err != nil {
		return nil, err
	}
	if fresh != nil {
		return fresh, nil
	}
	var receipt campaign.Receipt
	if err = json.Unmarshal(record, &receipt); err != nil {
		return nil, err
	}
	return s.Reader.Replay(ctx, receipt)
}
