// Package recruitmentpg binds earned recruitment writes to the authenticated
// ledger transaction. The ledger owns locking, rollback and durable replay.
package recruitmentpg

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/ice-rider/emberbound-arena/backend/internal/recruitment"
)

type Store struct{ DB *sql.DB }
type bound struct {
	tx    *sql.Tx
	owner string
}

func Bind(tx *sql.Tx, owner string) recruitment.Port { return bound{tx, owner} }

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func read(ctx context.Context, q queryer, owner string) (recruitment.Snapshot, error) {
	var s recruitment.Snapshot
	var h, c []byte
	// One statement gives a single MVCC snapshot even on a concurrent preview.
	err := q.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM guest_ticket_grants WHERE profile_id=$1)-COALESCE(r.spent,0),COALESCE(r.misses,0),
 (SELECT COALESCE(jsonb_object_agg(hero_id,true),'{}') FROM guest_heroes WHERE profile_id=$1),
 (SELECT COALESCE(jsonb_object_agg(hero_id,quantity),'{}') FROM guest_hero_copies WHERE profile_id=$1)
 FROM (VALUES(1)) dummy(n) LEFT JOIN guest_recruitment r ON r.profile_id=$1 AND r.pool_version=$2`, owner, recruitment.Version).Scan(&s.Tickets, &s.Misses, &h, &c)
	if err == nil {
		err = json.Unmarshal(h, &s.Owned)
	}
	if err == nil {
		err = json.Unmarshal(c, &s.Copies)
	}
	return s, err
}
func (s Store) Read(ctx context.Context, owner string) (recruitment.Snapshot, error) {
	return read(ctx, s.DB, owner)
}
func (b bound) Snapshot(ctx context.Context) (recruitment.Snapshot, error) {
	return read(ctx, b.tx, b.owner)
}
func (b bound) Apply(ctx context.Context, r recruitment.Receipt) error {
	_, err := b.tx.ExecContext(ctx, `INSERT INTO guest_recruitment(profile_id,pool_version,spent,misses) VALUES($1,$2,$3,$4)
 ON CONFLICT(profile_id,pool_version) DO UPDATE SET spent=guest_recruitment.spent+excluded.spent,misses=excluded.misses`, b.owner, r.PoolVersion, r.TicketsSpent, r.MissesAfter)
	if err != nil {
		return err
	}
	if r.Outcome == "new" {
		_, err = b.tx.ExecContext(ctx, "INSERT INTO guest_heroes(profile_id,hero_id) VALUES($1,$2)", b.owner, r.HeroID)
	} else {
		_, err = b.tx.ExecContext(ctx, `INSERT INTO guest_hero_copies(profile_id,hero_id,quantity) VALUES($1,$2,1)
 ON CONFLICT(profile_id,hero_id) DO UPDATE SET quantity=guest_hero_copies.quantity+1`, b.owner, r.HeroID)
	}
	return err
}
