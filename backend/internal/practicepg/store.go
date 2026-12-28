// Package practicepg isolates sparring state from permanent progression and rewards.
package practicepg

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipmentpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/practice"
)

type Store struct{ DB *sql.DB }
type bound struct {
	tx    *sql.Tx
	owner string
}

func Bind(tx *sql.Tx, owner string) practice.Write { return bound{tx, owner} }
func (s Store) Read(ctx context.Context, owner string) (practice.State, error) {
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return practice.State{}, e
	}
	defer func() { _ = tx.Rollback() }()
	out, e := (bound{tx, owner}).State(ctx)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
func (b bound) State(ctx context.Context) (practice.State, error) {
	out := practice.State{Owned: map[string]campaign.Owned{}}
	if e := b.tx.QueryRowContext(ctx, "SELECT COALESCE((SELECT revision FROM guest_practice_state WHERE profile_id=$1),0)", b.owner).Scan(&out.Revision); e != nil {
		return out, e
	}
	gear, e := equipmentpg.All(ctx, b.tx, b.owner)
	if e != nil {
		return out, e
	}
	rows, e := b.tx.QueryContext(ctx, `SELECT h.hero_id,h.level,COALESCE(s.slot,0) FROM guest_heroes h LEFT JOIN guest_practice_slots s USING(profile_id,hero_id) WHERE h.profile_id=$1`, b.owner)
	if e != nil {
		return out, e
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var level, slot int
		if e = rows.Scan(&id, &level, &slot); e != nil {
			return out, e
		}
		g, ok := gear[id]
		if !ok {
			return out, errors.New("owned loadout missing")
		}
		out.Owned[id] = campaign.Owned{Level: level, Loadout: g}
		if slot > 0 {
			out.Slots[slot-1] = id
		}
	}
	return out, rows.Err()
}
func (b bound) Assign(ctx context.Context, slot int, id string) error {
	_, e := b.tx.ExecContext(ctx, "DELETE FROM guest_practice_slots WHERE profile_id=$1 AND slot=$2", b.owner, slot)
	if e != nil {
		return e
	}
	if id != "" {
		if _, e = b.tx.ExecContext(ctx, "INSERT INTO guest_practice_slots(profile_id,slot,hero_id) VALUES($1,$2,$3)", b.owner, slot, id); e != nil {
			return e
		}
	}
	_, e = b.tx.ExecContext(ctx, "INSERT INTO guest_practice_state(profile_id,revision) VALUES($1,1) ON CONFLICT(profile_id) DO UPDATE SET revision=guest_practice_state.revision+1", b.owner)
	return e
}
func (b bound) Archive(ctx context.Context, id string, r json.RawMessage) (campaign.Receipt, error) {
	_, e := b.tx.ExecContext(ctx, "INSERT INTO guest_practice_battles(profile_id,battle_id,result) VALUES($1,$2,$3)", b.owner, id, []byte(r))
	return campaign.Receipt{Owner: b.owner, BattleID: id}, e
}
func (s Store) Replay(ctx context.Context, r campaign.Receipt) (json.RawMessage, error) {
	var raw []byte
	e := s.DB.QueryRowContext(ctx, "SELECT result FROM guest_practice_battles WHERE profile_id=$1 AND battle_id=$2", r.Owner, r.BattleID).Scan(&raw)
	return raw, e
}
