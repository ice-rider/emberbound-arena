// Package ledger defines the transaction boundary for server-owned game resources.
// No transport or storage adapter types appear in the application API.
package ledger

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"regexp"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
)

const Coins = "coins"

var (
	ErrInvalid      = errors.New("invalid resource command")
	ErrConflict     = errors.New("idempotency key already used for a different command")
	ErrInsufficient = errors.New("insufficient resource balance")
	ErrOverflow     = errors.New("resource balance exceeds int64")
	identifier      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]*$`)
)

func ValidLabel(s string, max int) bool { return len(s) <= max && identifier.MatchString(s) }

// Command is constructed from a typed, normalized intent, never from derived
// rewards or the live balance. An identical retry after a level change must match.
type Command struct {
	Key, Kind string
	Version   int32
	Hash      [32]byte
}

func NewCommand(key, kind string, version int32, intent any) (Command, error) {
	c := Command{Key: key, Kind: kind, Version: version}
	if !c.Valid() {
		return Command{}, ErrInvalid
	}
	b, err := json.Marshal(intent)
	if err != nil {
		return Command{}, err
	}
	c.Hash = sha256.Sum256(b)
	return c, nil
}
func (c Command) Valid() bool {
	return c.Version > 0 && ValidLabel(c.Key, 128) && ValidLabel(c.Kind, 64)
}

// NextBalance checks without ever negating MinInt64 or adding before checking overflow.
func NextBalance(current, delta int64) (int64, error) {
	switch {
	case current < 0 || delta == 0:
		return 0, ErrInvalid
	case delta < -current:
		return 0, ErrInsufficient
	case delta > math.MaxInt64-current:
		return 0, ErrOverflow
	default:
		return current + delta, nil
	}
}

// Tx exposes repository ports bound to the same owner and transaction as Post.
// The feature computes signed deltas and reasons server-side; HTTP has no grant API.
type Tx[P any] interface {
	Ports() P
	Post(context.Context, string, int64, string) (int64, error)
}
type Work[P any] func(context.Context, Tx[P]) (json.RawMessage, error)
type Store[P any] interface {
	Run(context.Context, string, Command, Work[P]) (json.RawMessage, error)
	Balance(context.Context, string, string) (int64, error)
}
type Auth interface {
	Authenticate(context.Context, string) (guest.Profile, error)
}
type Service[P any] struct {
	Auth  Auth
	Store Store[P]
}

func (s Service[P]) Execute(ctx context.Context, token string, c Command, work Work[P]) (json.RawMessage, error) {
	p, err := s.Auth.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	if !c.Valid() || work == nil {
		return nil, ErrInvalid
	}
	return s.Store.Run(ctx, p.ID, c, work)
}
func (s Service[P]) Coins(ctx context.Context, token string) (int64, error) {
	p, err := s.Auth.Authenticate(ctx, token)
	if err != nil {
		return 0, err
	}
	return s.Store.Balance(ctx, p.ID, Coins)
}
