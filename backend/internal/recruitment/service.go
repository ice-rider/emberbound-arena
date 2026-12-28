// Package recruitment resolves earned acquisition on the server. It knows neither
// SQL nor the HTTP transport and cannot access a premium wallet.
package recruitment

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"

	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
)

const Version = "shoal.v1"

var (
	ErrPool    = errors.New("unknown recruitment pool")
	ErrIntent  = errors.New("invalid recruitment intent")
	ErrTickets = errors.New("insufficient earned tickets")
	ErrChoice  = errors.New("explicit hero selection required")
	ErrTarget  = errors.New("hero cannot be selected")
	ErrQuote   = errors.New("stale recruitment quote")
)

type Weight struct {
	HeroID string `json:"heroId"`
	BP     int    `json:"bp"`
}
type Rules struct {
	Weights                                                   []Weight
	DrawCost, ChoiceCost, PityAfterDuplicates, PityChoiceCost int
}
type Entry struct {
	Weight
	Owned  bool  `json:"owned"`
	Copies int64 `json:"copies"`
}
type Offer struct {
	PoolVersion    string   `json:"poolVersion"`
	Tickets        int      `json:"tickets"`
	Misses         int      `json:"misses"`
	Entries        []Entry  `json:"entries"`
	ChoiceRequired bool     `json:"choiceRequired"`
	DrawCost       int      `json:"drawCost"`
	ChoiceCost     int      `json:"choiceCost"`
	Selectable     []string `json:"selectable"`
	NewBP          int      `json:"newBp"`
	Quote          string   `json:"quote"`
}
type Snapshot struct {
	Tickets, Misses int
	Owned           map[string]bool
	Copies          map[string]int64
}
type Intent struct {
	PoolVersion string `json:"poolVersion"`
	Mode        string `json:"mode"`
	HeroID      string `json:"heroId,omitempty"`
}
type Grant struct {
	Kind  string `json:"kind"`
	Units int    `json:"units"`
}
type Receipt struct {
	PoolVersion  string `json:"poolVersion"`
	Mode         string `json:"mode"`
	TicketsSpent int    `json:"ticketsSpent"`
	Tickets      int    `json:"tickets"`
	HeroID       string `json:"heroId"`
	Outcome      string `json:"outcome"`
	Grant        Grant  `json:"grant"`
	MissesBefore int    `json:"missesBefore"`
	MissesAfter  int    `json:"missesAfter"`
}
type Port interface {
	Snapshot(context.Context) (Snapshot, error)
	Apply(context.Context, Receipt) error
}
type Reader interface {
	Read(context.Context, string) (Snapshot, error)
}
type Service struct {
	Rules    Rules
	Reader   Reader
	Commands ledger.Service[Port]
	Roll     func() (int, error)
}

func RandomRoll() (int, error) {
	v, e := rand.Int(rand.Reader, big.NewInt(10000))
	if e != nil {
		return 0, e
	}
	return int(v.Int64()), nil
}
func (r Rules) offer(s Snapshot) Offer {
	o := Offer{PoolVersion: Version, Tickets: s.Tickets, Misses: s.Misses, DrawCost: r.DrawCost, ChoiceCost: r.ChoiceCost, Selectable: []string{}, Entries: []Entry{}}
	for _, w := range r.Weights {
		owned := s.Owned[w.HeroID]
		o.Entries = append(o.Entries, Entry{w, owned, s.Copies[w.HeroID]})
		if !owned {
			o.NewBP += w.BP
			o.Selectable = append(o.Selectable, w.HeroID)
		}
	}
	if len(o.Selectable) > 0 && s.Misses == r.PityAfterDuplicates {
		o.ChoiceRequired = true
		o.ChoiceCost = r.PityChoiceCost
	}
	// The displayed terms include odds, owned targets, personal copies, pity and
	// price. Their digest is an optimistic precondition, not authentication.
	raw, _ := json.Marshal(o)
	sum := sha256.Sum256(raw)
	o.Quote = hex.EncodeToString(sum[:])
	return o
}
func (s Service) Preview(ctx context.Context, token string) (Offer, error) {
	p, e := s.Commands.Auth.Authenticate(ctx, token)
	if e != nil {
		return Offer{}, e
	}
	v, e := s.Reader.Read(ctx, p.ID)
	if e != nil {
		return Offer{}, e
	}
	return s.Rules.offer(v), nil
}
func (s Service) Recruit(ctx context.Context, token, key, quote string, intent Intent) (json.RawMessage, error) {
	if intent.Mode != "draw" && intent.Mode != "choose" || intent.Mode == "draw" && intent.HeroID != "" || intent.Mode == "choose" && intent.HeroID == "" {
		return nil, ErrIntent
	}
	command, e := ledger.NewCommand(key, "recruitment.redeem", 1, struct {
		Intent Intent
		Quote  string
	}{intent, quote})
	if e != nil {
		return nil, e
	}
	return s.Commands.Execute(ctx, token, command, func(ctx context.Context, u ledger.Tx[Port]) (json.RawMessage, error) {
		if intent.PoolVersion != Version {
			return nil, ErrPool
		}
		p := u.Ports()
		state, e := p.Snapshot(ctx)
		if e != nil {
			return nil, e
		}
		o := s.Rules.offer(state)
		// Refuse to spend even one ticket under changed terms. Idempotent replays
		// are resolved before this callback and do not compare a new quote.
		if intent.Mode == "draw" && o.Tickets == 0 {
			return nil, ErrTickets
		}
		if quote != o.Quote {
			return nil, ErrQuote
		}
		r, e := resolve(o, intent, s.Roll)
		if e != nil {
			return nil, e
		}
		if e = p.Apply(ctx, r); e != nil {
			return nil, e
		}
		return json.Marshal(r)
	})
}
func resolve(o Offer, i Intent, roll func() (int, error)) (Receipt, error) {
	var zero Receipt
	hero := i.HeroID
	cost := o.DrawCost
	if i.Mode == "choose" {
		selectable := false
		for _, id := range o.Selectable {
			if id == hero {
				selectable = true
				break
			}
		}
		if !selectable {
			return zero, ErrTarget
		}
		cost = o.ChoiceCost
	} else if o.ChoiceRequired {
		return zero, ErrChoice
	}
	if o.Tickets < cost {
		return zero, ErrTickets
	}
	if i.Mode == "draw" {
		v, e := roll()
		if e != nil {
			return zero, e
		}
		if v < 0 || v >= 10000 {
			return zero, ErrIntent
		}
		for _, w := range o.Entries {
			v -= w.BP
			if v < 0 {
				hero = w.HeroID
				break
			}
		}
	}
	r := Receipt{PoolVersion: Version, Mode: i.Mode, TicketsSpent: cost, Tickets: o.Tickets - cost, HeroID: hero, Outcome: "new", Grant: Grant{"hero_level_1", 1}, MissesBefore: o.Misses}
	for _, v := range o.Entries {
		if v.HeroID == hero && v.Owned {
			r.Outcome = "duplicate"
			r.Grant.Kind = "hero_copy"
			if len(o.Selectable) > 0 {
				r.MissesAfter = o.Misses + 1
			}
			break
		}
	}
	return r, nil
}
