// Package heroupgrade grants a single level against a current, server-priced offer.
package heroupgrade

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
)

const Version = "progression.v1"
const Cap = 10

var (
	ErrNotOwned = errors.New("hero not owned")
	ErrStale    = errors.New("upgrade quote has changed")
	ErrCap      = errors.New("hero is at level cap")
	ErrState    = errors.New("invalid persisted hero state")
)

// Snapshot is a single-snapshot read: never combine levels and coins read at different times.
type Snapshot interface {
	Read(context.Context, string, string) (int, int64, error)
}
type OwnedHero interface {
	Level(context.Context, string) (int, error)
	Advance(context.Context, string, int) error
}
type StatsAt func(hero string, level int) (battle.Stats, error)
type Service struct {
	Auth     ledger.Auth
	View     Snapshot
	Commands ledger.Service[OwnedHero]
	Stats    StatsAt
}

type Offer struct {
	Level int          `json:"level"`
	Cost  string       `json:"cost"`
	Stats battle.Stats `json:"stats"`
	Quote string       `json:"quote"`
}
type Preview struct {
	Version   string       `json:"progressionVersion"`
	Hero      string       `json:"heroId"`
	Level     int          `json:"level"`
	Max       int          `json:"maxLevel"`
	Stats     battle.Stats `json:"stats"`
	Next      *Offer       `json:"next"`
	Coins     string       `json:"coins"`
	CanAfford bool         `json:"canAfford"`
}

func price(level int) int64 { return int64(45 + 15*(level-1)) }

// A quote is an opaque precondition, not an authorization credential or a client price.
func quote(hero string, level int) string {
	h := sha256.Sum256([]byte(Version + "\x00" + hero + "\x00" + strconv.Itoa(level)))
	return hex.EncodeToString(h[:])
}

func (s Service) preview(hero string, level int, coins int64) (Preview, error) {
	if level < 1 || level > Cap || coins < 0 {
		return Preview{}, ErrState
	}
	stats, err := s.Stats(hero, level)
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Version: Version, Hero: hero, Level: level, Max: Cap, Stats: stats, Coins: strconv.FormatInt(coins, 10)}
	if level < Cap {
		next, e := s.Stats(hero, level+1)
		if e != nil {
			return Preview{}, e
		}
		cost := price(level)
		p.Next = &Offer{Level: level + 1, Cost: strconv.FormatInt(cost, 10), Stats: next, Quote: quote(hero, level)}
		p.CanAfford = coins >= cost
	}
	return p, nil
}
func (s Service) Preview(ctx context.Context, token, hero string) (Preview, error) {
	p, e := s.Auth.Authenticate(ctx, token)
	if e != nil {
		return Preview{}, e
	}
	level, balance, e := s.View.Read(ctx, p.ID, hero)
	if e != nil {
		return Preview{}, e
	}
	return s.preview(hero, level, balance)
}
func (s Service) Upgrade(ctx context.Context, token, hero, key, offerQuote string) (json.RawMessage, error) {
	intent := struct{ Hero, Quote string }{hero, offerQuote}
	cmd, e := ledger.NewCommand(key, "hero.upgrade", 1, intent)
	if e != nil {
		return nil, e
	}
	return s.Commands.Execute(ctx, token, cmd, func(ctx context.Context, tx ledger.Tx[OwnedHero]) (json.RawMessage, error) {
		h := tx.Ports()
		level, e := h.Level(ctx, hero)
		if e != nil {
			return nil, e
		}
		if level < 1 || level > Cap {
			return nil, ErrState
		}
		if level == Cap {
			return nil, ErrCap
		}
		if quote(hero, level) != offerQuote {
			return nil, ErrStale
		}
		balance, e := tx.Post(ctx, ledger.Coins, -price(level), "hero.upgrade")
		if e != nil {
			return nil, e
		}
		if e = h.Advance(ctx, hero, level); e != nil {
			return nil, e
		}
		p, e := s.preview(hero, level+1, balance)
		if e != nil {
			return nil, e
		}
		return json.Marshal(p)
	})
}
