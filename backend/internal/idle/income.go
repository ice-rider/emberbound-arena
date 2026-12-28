// Package idle implements the campaign's passive chest in whole UTC seconds.
// A cursor is an accounting boundary, not a sliding window: only the FIRST
// CapSeconds after a claim earn coins, even across many intervening victories.
package idle

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
)

const Hour int64 = 3600

type Cursor struct {
	At, Used, Rate, Whole, Remainder int64
}

// Advance preserves the high-water mark if the wall clock goes backwards.
func (s Cursor) Advance(now, cap int64) Cursor {
	if now <= s.At {
		return s
	}
	dt := min(now-s.At, cap-s.Used)
	n := dt*s.Rate + s.Remainder
	s.Whole += n / Hour
	s.Remainder = n % Hour
	s.Used += dt
	s.At = now
	return s
}

func (s Cursor) Raise(at, rate, cap int64) Cursor {
	s = s.Advance(at, cap)
	s.Rate = max(s.Rate, rate)
	return s
}

func (s Cursor) Collect() (Cursor, int64) {
	reward := s.Whole
	s.Used, s.Whole = 0, 0
	return s, reward
}

type Preview struct {
	AsOf           time.Time `json:"asOf"`
	Coins          string    `json:"coins"`
	CoinsPerHour   int64     `json:"coinsPerHour"`
	ElapsedSeconds int64     `json:"elapsedSeconds"`
	CapSeconds     int64     `json:"capSeconds"`
}

func (s Cursor) Preview(cap int64) Preview {
	return Preview{time.Unix(s.At, 0).UTC(), strconv.FormatInt(s.Whole, 10), s.Rate, s.Used, cap}
}

type Receipt struct {
	AsOf         time.Time `json:"asOf"`
	ClaimedCoins string    `json:"claimedCoins"`
}

// These repositories are already bound to the authenticated owner; Write
// participates in the same SQL transaction as the wallet posting.
type Account interface {
	Collect(context.Context) (Receipt, int64, error)
}
type Reader interface {
	Preview(context.Context, string) (Preview, error)
}
type Service struct {
	Auth     ledger.Auth
	Reader   Reader
	Commands ledger.Service[Account]
}

func (s Service) Preview(ctx context.Context, token string) (Preview, error) {
	p, err := s.Auth.Authenticate(ctx, token)
	if err != nil {
		return Preview{}, err
	}
	return s.Reader.Preview(ctx, p.ID)
}
func (s Service) Claim(ctx context.Context, token, key string) (json.RawMessage, error) {
	c, err := ledger.NewCommand(key, "idle.claim", 1, struct{}{})
	if err != nil {
		return nil, err
	}
	return s.Commands.Execute(ctx, token, c, func(ctx context.Context, tx ledger.Tx[Account]) (json.RawMessage, error) {
		receipt, coins, err := tx.Ports().Collect(ctx)
		if err != nil {
			return nil, err
		}
		if coins > 0 {
			if _, err = tx.Post(ctx, ledger.Coins, coins, "idle.claim"); err != nil {
				return nil, err
			}
		}
		return json.Marshal(receipt)
	})
}
