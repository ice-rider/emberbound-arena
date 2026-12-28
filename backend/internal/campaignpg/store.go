// Package campaignpg binds campaign state and first-clear checkpoints to the resource transaction.
package campaignpg

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipmentpg"
)

type RateCheckpoint func(ctx context.Context, tx *sql.Tx, profileID string, now time.Time, coinsPerHour int64) error
type Store struct {
	db         *sql.DB
	checkpoint RateCheckpoint
}

func New(db *sql.DB, checkpoint RateCheckpoint) *Store { return &Store{db, checkpoint} }

type bound struct {
	tx         *sql.Tx
	owner      string
	checkpoint RateCheckpoint
}

func (s *Store) Bind(tx *sql.Tx, owner string) campaign.Tx { return bound{tx, owner, s.checkpoint} }
func (s *Store) State(ctx context.Context, owner, version string) (campaign.State, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return campaign.State{}, e
	}
	defer func() { _ = tx.Rollback() }()
	snapshot, e := (bound{tx: tx, owner: owner}).State(ctx, version)
	if e != nil {
		return campaign.State{}, e
	}
	return snapshot, tx.Commit()
}
func (b bound) State(ctx context.Context, version string) (campaign.State, error) {
	s := campaign.State{Levels: map[string]int{}, Clears: map[string]bool{}}
	rows, e := b.tx.QueryContext(ctx, "SELECT hero_id,level FROM guest_heroes WHERE profile_id=$1", b.owner)
	if e != nil {
		return s, e
	}
	for rows.Next() {
		var id string
		var level int
		if e = rows.Scan(&id, &level); e != nil {
			_ = rows.Close()
			return s, e
		}
		s.Levels[id] = level
	}
	if e = rows.Err(); e != nil {
		return s, e
	}
	rows, e = b.tx.QueryContext(ctx, "SELECT node_id FROM guest_campaign_clears WHERE profile_id=$1 AND campaign_version=$2", b.owner, version)
	if e != nil {
		return s, e
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return s, e
		}
		s.Clears[id] = true
	}
	return s, rows.Err()
}
func (b bound) Clear(ctx context.Context, version string, n campaign.Node) (bool, error) {
	var now time.Time
	e := b.tx.QueryRowContext(ctx, `INSERT INTO guest_campaign_clears(profile_id,campaign_version,node_id,cleared_at)
 VALUES($1,$2,$3,clock_timestamp()) ON CONFLICT DO NOTHING RETURNING cleared_at`, b.owner, version, n.ID).Scan(&now)
	if errors.Is(e, sql.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	if b.checkpoint != nil {
		e = b.checkpoint(ctx, b.tx, b.owner, now.UTC(), n.CoinsPerHour)
	}
	return e == nil, e
}
func (b bound) Loadouts(ctx context.Context) (map[string]equipment.Loadout, error) {
	return equipmentpg.All(ctx, b.tx, b.owner)
}
func (b bound) Archive(ctx context.Context, id string, body json.RawMessage, snapshot campaign.Snapshot) (campaign.Receipt, error) {
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return campaign.Receipt{}, err
	}
	_, err = b.tx.ExecContext(ctx, "INSERT INTO guest_campaign_battles(profile_id,battle_id,result,snapshot) VALUES($1,$2,$3,$4)", b.owner, id, []byte(body), raw)
	return campaign.Receipt{Owner: b.owner, BattleID: id}, err
}
func (s *Store) Replay(ctx context.Context, r campaign.Receipt) (json.RawMessage, error) {
	var data []byte
	err := s.db.QueryRowContext(ctx, "SELECT result FROM guest_campaign_battles WHERE profile_id=$1 AND battle_id=$2", r.Owner, r.BattleID).Scan(&data)
	return data, err
}
