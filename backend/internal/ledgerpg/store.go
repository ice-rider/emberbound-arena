// Package ledgerpg serializes economic commands for one authenticated profile.
// A new command's feature state, wallet, entries and replay result commit together.
package ledgerpg

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
)

type Store[P any] struct {
	db   *sql.DB
	bind func(*sql.Tx, string) P
}

func New[P any](db *sql.DB, bind func(*sql.Tx, string) P) *Store[P] { return &Store[P]{db, bind} }

// Balance is authoritative even when no wallet has been created yet.
func (s *Store[P]) Balance(ctx context.Context, owner, currency string) (int64, error) {
	if currency != ledger.Coins {
		return 0, ledger.ErrInvalid
	}
	var balance int64
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE((SELECT balance FROM resource_wallets WHERE profile_id=$1 AND currency=$2), 0)", owner, currency).Scan(&balance)
	return balance, err
}

func (s *Store[P]) Run(ctx context.Context, owner string, c ledger.Command, work ledger.Work[P]) (json.RawMessage, error) {
	if !c.Valid() || work == nil {
		return nil, ledger.ErrInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// Each subsequent statement gets a fresh snapshot after the owner lock was won.
	var locked string
	if err = tx.QueryRowContext(ctx, "SELECT id FROM guest_profiles WHERE id=$1 FOR UPDATE", owner).Scan(&locked); err != nil {
		return nil, err
	}
	response, err := prior(ctx, tx, owner, c)
	if err == nil {
		return response, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	u := &unit[P]{tx: tx, owner: owner, key: c.Key, ports: s.bind(tx, owner)}
	response, err = work(ctx, u)
	if err != nil {
		return nil, err
	}
	if u.failed != nil {
		return nil, u.failed
	}
	if len(response) > 262144 || !json.Valid(response) {
		return nil, ledger.ErrInvalid
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO resource_commands(profile_id,command_key,kind,version,intent_hash,result) VALUES($1,$2,$3,$4,$5,$6)", owner, c.Key, c.Kind, c.Version, c.Hash[:], []byte(response))
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return response, nil
}

func prior(ctx context.Context, tx *sql.Tx, owner string, c ledger.Command) (json.RawMessage, error) {
	var kind string
	var version int32
	var fingerprint, output []byte
	err := tx.QueryRowContext(ctx, "SELECT kind,version,intent_hash,result FROM resource_commands WHERE profile_id=$1 AND command_key=$2", owner, c.Key).Scan(&kind, &version, &fingerprint, &output)
	if err != nil {
		return nil, err
	}
	if kind != c.Kind || version != c.Version || !bytes.Equal(fingerprint, c.Hash[:]) {
		return nil, ledger.ErrConflict
	}
	return output, nil
}

type unit[P any] struct {
	tx         *sql.Tx
	owner, key string
	ports      P
	line       int
	failed     error
}

func (u *unit[P]) Ports() P { return u.ports }
func (u *unit[P]) Post(ctx context.Context, currency string, delta int64, reason string) (int64, error) {
	if u.failed != nil {
		return 0, u.failed
	}
	b, err := u.post(ctx, currency, delta, reason)
	u.failed = err
	return b, err
}
func (u *unit[P]) post(ctx context.Context, currency string, delta int64, reason string) (int64, error) {
	if currency != ledger.Coins || !ledger.ValidLabel(reason, 128) {
		return 0, ledger.ErrInvalid
	}
	var current int64
	err := u.tx.QueryRowContext(ctx, "SELECT balance FROM resource_wallets WHERE profile_id=$1 AND currency=$2", u.owner, currency).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	next, err := ledger.NextBalance(current, delta)
	if err != nil {
		return 0, err
	}
	_, err = u.tx.ExecContext(ctx, `INSERT INTO resource_wallets(profile_id,currency,balance) VALUES($1,$2,$3)
 ON CONFLICT (profile_id,currency) DO UPDATE SET balance=excluded.balance`, u.owner, currency, next)
	if err != nil {
		return 0, err
	}
	u.line++
	_, err = u.tx.ExecContext(ctx, `INSERT INTO resource_lines(profile_id,command_key,line_no,currency,delta,balance_after,reason)
 VALUES($1,$2,$3,$4,$5,$6,$7)`, u.owner, u.key, u.line, currency, delta, next, reason)
	return next, err
}
