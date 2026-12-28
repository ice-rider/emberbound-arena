// Package heroupgradepg binds the verified guest and their hero to one ledger transaction.
package heroupgradepg

import (
	"context"
	"database/sql"
	"errors"
	"github.com/ice-rider/emberbound-arena/backend/internal/heroupgrade"
)

type Snapshot struct{ DB *sql.DB }

func (s Snapshot) Read(ctx context.Context, owner, hero string) (level int, balance int64, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT h.level, COALESCE(w.balance,0)
 FROM guest_heroes h LEFT JOIN resource_wallets w ON w.profile_id=h.profile_id AND w.currency='coins'
 WHERE h.profile_id=$1 AND h.hero_id=$2`, owner, hero).Scan(&level, &balance)
	return level, balance, ownership(err)
}

type owned struct {
	tx    *sql.Tx
	owner string
}

func Bind(tx *sql.Tx, owner string) heroupgrade.OwnedHero { return owned{tx, owner} }
func (s owned) Level(ctx context.Context, hero string) (int, error) {
	var level int
	e := s.tx.QueryRowContext(ctx, "SELECT level FROM guest_heroes WHERE profile_id=$1 AND hero_id=$2 FOR UPDATE", s.owner, hero).Scan(&level)
	return level, ownership(e)
}
func ownership(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return heroupgrade.ErrNotOwned
	}
	return err
}
func (s owned) Advance(ctx context.Context, hero string, old int) error {
	r, e := s.tx.ExecContext(ctx, "UPDATE guest_heroes SET level=level+1 WHERE profile_id=$1 AND hero_id=$2 AND level=$3", s.owner, hero, old)
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e == nil && n != 1 {
		return heroupgrade.ErrStale
	}
	return e
}
