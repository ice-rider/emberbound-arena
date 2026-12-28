// Package idlepg binds the chest cursor and rate-change hook to the existing
// profile lock held by the ledger. It never credits wallets or commits a caller's tx.
package idlepg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/idle"
)

type Clock func(context.Context, *sql.Tx) (time.Time, error)

func ServerTime(ctx context.Context, tx *sql.Tx) (time.Time, error) {
	var t time.Time
	err := tx.QueryRowContext(ctx, "SELECT clock_timestamp()").Scan(&t)
	return t.UTC(), err
}

type Store struct {
	db        *sql.DB
	version   string
	base, cap int64
	rates     map[string]int64
	clock     Clock
}

func New(db *sql.DB, version string, base, cap int64, rates map[string]int64, clock Clock) (*Store, error) {
	if version != "campaign.v1" || base != 120 || cap != 36000 || clock == nil || len(rates) == 0 {
		return nil, errors.New("invalid idle economy")
	}
	values := make(map[string]int64, len(rates))
	for id, rate := range rates {
		if id == "" || rate <= 0 || rate > 1000000 {
			return nil, errors.New("invalid idle rate")
		}
		values[id] = rate
	}
	return &Store{db, version, base, cap, values, clock}, nil
}

type account struct {
	store *Store
	tx    *sql.Tx
	owner string
}

func (s *Store) Bind(tx *sql.Tx, id string) idle.Account { return account{s, tx, id} }

// A single snapshot includes both cursor and first-clear history (when upgrading
// existing players from stage 02-04). Preview never writes, locks or opens the chest.
func (s *Store) Preview(ctx context.Context, owner string) (idle.Preview, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return idle.Preview{}, err
	}
	defer func() { _ = tx.Rollback() }()
	now, err := s.clock(ctx, tx)
	if err != nil {
		return idle.Preview{}, err
	}
	c, err := s.load(ctx, tx, owner)
	if err != nil {
		return idle.Preview{}, err
	}
	return c.Advance(now.Unix(), s.cap).Preview(s.cap), nil
}
func (a account) Collect(ctx context.Context) (idle.Receipt, int64, error) {
	c, err := a.store.load(ctx, a.tx, a.owner)
	if err != nil {
		return idle.Receipt{}, 0, err
	}
	// Ledger has already taken the per-profile write lock. Freeze the clock once here.
	at, err := a.store.clock(ctx, a.tx)
	if err != nil {
		return idle.Receipt{}, 0, err
	}
	c, coins := c.Advance(at.Unix(), a.store.cap).Collect()
	if err = save(ctx, a.tx, a.owner, c); err != nil {
		return idle.Receipt{}, 0, err
	}
	return idle.Receipt{AsOf: time.Unix(c.At, 0).UTC(), ClaimedCoins: strconv.FormatInt(coins, 10)}, coins, nil
}

// CheckpointRate runs in the caller's (first-clear) transaction. Existing
// unclaimed earnings stay at their historical rate and keep the same cap window.
func (s *Store) CheckpointRate(ctx context.Context, tx *sql.Tx, owner string, at time.Time, rate int64) error {
	if rate < 1 || rate > 1000000 {
		return errors.New("invalid new idle rate")
	}
	c, err := s.load(ctx, tx, owner)
	if err != nil {
		return err
	}
	return save(ctx, tx, owner, c.Raise(at.Unix(), rate, s.cap))
}
func (s *Store) load(ctx context.Context, tx *sql.Tx, owner string) (idle.Cursor, error) {
	var c idle.Cursor
	err := tx.QueryRowContext(ctx, `SELECT cursor_second,used_seconds,coins_per_hour,whole_coins,remainder
 FROM guest_idle_cursors WHERE profile_id=$1`, owner).Scan(&c.At, &c.Used, &c.Rate, &c.Whole, &c.Remainder)
	if !errors.Is(err, sql.ErrNoRows) {
		return c, err
	}
	var created time.Time
	if err = tx.QueryRowContext(ctx, "SELECT created_at FROM guest_profiles WHERE id=$1", owner).Scan(&created); err != nil {
		return c, err
	}
	c = idle.Cursor{At: created.Unix(), Rate: s.base}
	rows, err := tx.QueryContext(ctx, `SELECT node_id,cleared_at FROM guest_campaign_clears WHERE profile_id=$1 AND campaign_version=$2 ORDER BY cleared_at,node_id`, owner, s.version)
	if err != nil {
		return c, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var node string
		var at time.Time
		if err := rows.Scan(&node, &at); err != nil {
			return c, err
		}
		rate, ok := s.rates[node]
		if !ok {
			return c, fmt.Errorf("unknown cleared node %q for %s", node, s.version)
		}
		c = c.Raise(at.Unix(), rate, s.cap)
	}
	return c, rows.Err()
}
func save(ctx context.Context, tx *sql.Tx, owner string, c idle.Cursor) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO guest_idle_cursors(profile_id,cursor_second,used_seconds,coins_per_hour,whole_coins,remainder)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(profile_id) DO UPDATE SET cursor_second=EXCLUDED.cursor_second,
 used_seconds=EXCLUDED.used_seconds,coins_per_hour=EXCLUDED.coins_per_hour,whole_coins=EXCLUDED.whole_coins,remainder=EXCLUDED.remainder`,
		owner, c.At, c.Used, c.Rate, c.Whole, c.Remainder)
	return err
}
