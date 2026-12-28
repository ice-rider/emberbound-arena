// Package guestpg persists guest profiles, bearer digests and owned inventory.
package guestpg

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
)

type Store struct{ DB *sql.DB }

var _ guest.Store = Store{}

func (s Store) Create(ctx context.Context, digest [32]byte, ttl time.Duration) (guest.Profile, error) {
	// Both inserts form a single SQL statement: a session creation failure
	// cannot leave an orphaned profile. Expiry is derived from the database clock.
	var p guest.Profile
	err := s.DB.QueryRowContext(ctx, `
 WITH p AS (INSERT INTO guest_profiles DEFAULT VALUES RETURNING id, created_at),
 sess AS (INSERT INTO guest_sessions(token_hash, profile_id, expires_at)
 SELECT $1,id, now() + $2::bigint * interval '1 second' FROM p RETURNING profile_id)
 SELECT p.id,p.created_at FROM p JOIN sess ON sess.profile_id = p.id`, digest[:], int64(ttl/time.Second)).Scan(&p.ID, &p.CreatedAt)
	return p, err
}
func (s Store) Resolve(ctx context.Context, digest [32]byte) (guest.Profile, error) {
	var p guest.Profile
	err := s.DB.QueryRowContext(ctx, `
 SELECT p.id,p.created_at FROM guest_sessions s JOIN guest_profiles p ON p.id=s.profile_id
 WHERE s.token_hash=$1 AND s.revoked_at IS NULL AND s.expires_at > now()`, digest[:]).Scan(&p.ID, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return guest.Profile{}, guest.ErrUnauthenticated
	}
	return p, err
}
func (s Store) Inventory(ctx context.Context, id string) ([]guest.Item, error) {
	rows, err := s.DB.QueryContext(ctx, "SELECT item_id,item_key FROM guest_inventory WHERE profile_id=$1 UNION ALL SELECT instance_id,definition_id FROM guest_equipment_instances WHERE profile_id=$1 ORDER BY item_id", id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	items := []guest.Item{}
	for rows.Next() {
		var i guest.Item
		if err := rows.Scan(&i.ID, &i.Key); err != nil {
			return nil, err
		}
		items = append(items, i)
	}
	return items, rows.Err()
}
