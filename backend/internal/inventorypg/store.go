// Package inventorypg binds all mutations to the verified owner and ledger transaction.
package inventorypg

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ice-rider/emberbound-arena/backend/internal/equipmentpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventory"
)

type Reader struct{ DB *sql.DB }
type owned struct {
	tx    *sql.Tx
	owner string
}

func Bind(tx *sql.Tx, owner string) inventory.Work { return owned{tx, owner} }
func (s Reader) Read(ctx context.Context, owner string) (inventory.View, error) {
	tx, e := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if e != nil {
		return inventory.View{}, e
	}
	defer func() { _ = tx.Rollback() }()
	v, e := (owned{tx, owner}).Snapshot(ctx)
	if e != nil {
		return inventory.View{}, e
	}
	return v, tx.Commit()
}
func (s owned) Snapshot(ctx context.Context) (inventory.View, error) {
	v := inventory.View{Items: []inventory.OwnedItem{}, Heroes: []inventory.Hero{}}
	rows, e := s.tx.QueryContext(ctx, `SELECT h.hero_id,h.level,COALESCE(c.quantity,0) FROM guest_heroes h LEFT JOIN guest_hero_copies c USING(profile_id,hero_id) WHERE h.profile_id=$1 ORDER BY h.hero_id`, s.owner)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var h inventory.Hero
		if e = rows.Scan(&h.ID, &h.Level, &h.Copies); e != nil {
			_ = rows.Close()
			return v, e
		}
		v.Heroes = append(v.Heroes, h)
	}
	if e = rows.Err(); e != nil {
		_ = rows.Close()
		return v, e
	}
	_ = rows.Close()
	loads, e := equipmentpg.All(ctx, s.tx, s.owner)
	if e != nil {
		return v, e
	}
	for i := range v.Heroes {
		h := &v.Heroes[i]
		lo, ok := loads[h.ID]
		if !ok {
			return v, inventory.ErrState
		}
		h.Loadout = lo
	}
	rows, e = s.tx.QueryContext(ctx, `SELECT i.instance_id::text,i.definition_id,i.definition_version,i.source_node,COALESCE(e.hero_id,'') FROM guest_equipment_instances i LEFT JOIN guest_equipped_items e USING(profile_id,instance_id) WHERE i.profile_id=$1 ORDER BY i.source_node,i.definition_id`, s.owner)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var it inventory.OwnedItem
		if e = rows.Scan(&it.InstanceID, &it.DefinitionID, &it.Version, &it.Source, &it.EquippedBy); e != nil {
			_ = rows.Close()
			return v, e
		}
		v.Items = append(v.Items, it)
	}
	if e = rows.Err(); e != nil {
		_ = rows.Close()
		return v, e
	}
	_ = rows.Close()
	e = s.tx.QueryRowContext(ctx, `SELECT chosen_hero IS NULL,COALESCE(chosen_hero,'') FROM guest_starter_copy_choices WHERE profile_id=$1`, s.owner).Scan(&v.Choice.Available, &v.Choice.Chosen)
	if errors.Is(e, sql.ErrNoRows) {
		e = nil
	}
	return v, e
}
func (s owned) Set(ctx context.Context, hero, slot, instance string) error {
	var e error
	if instance == "" {
		_, e = s.tx.ExecContext(ctx, "DELETE FROM guest_equipped_items WHERE profile_id=$1 AND hero_id=$2 AND slot=$3", s.owner, hero, slot)
	} else {
		_, e = s.tx.ExecContext(ctx, `INSERT INTO guest_equipped_items(profile_id,hero_id,slot,instance_id) VALUES($1,$2,$3,$4) ON CONFLICT(profile_id,hero_id,slot) DO UPDATE SET instance_id=excluded.instance_id`, s.owner, hero, slot, instance)
	}
	if e != nil {
		return e
	}
	_, e = s.tx.ExecContext(ctx, "UPDATE guest_heroes SET equipment_revision=equipment_revision+1 WHERE profile_id=$1 AND hero_id=$2", s.owner, hero)
	return e
}
func one(r sql.Result, e error) error {
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return inventory.ErrStale
	}
	return nil
}
func (s owned) Ascend(ctx context.Context, hero string, old, cost int) error {
	if e := one(s.tx.ExecContext(ctx, "UPDATE guest_hero_copies SET quantity=quantity-$3 WHERE profile_id=$1 AND hero_id=$2 AND quantity>=$3", s.owner, hero, cost)); e != nil {
		return e
	}
	return one(s.tx.ExecContext(ctx, "UPDATE guest_heroes SET equipment_rank=equipment_rank+1,equipment_revision=equipment_revision+1 WHERE profile_id=$1 AND hero_id=$2 AND equipment_rank=$3", s.owner, hero, old))
}
func (s owned) Choose(ctx context.Context, hero string) error {
	if e := one(s.tx.ExecContext(ctx, "UPDATE guest_starter_copy_choices SET chosen_hero=$2 WHERE profile_id=$1 AND chosen_hero IS NULL", s.owner, hero)); e != nil {
		return e
	}
	_, e := s.tx.ExecContext(ctx, `INSERT INTO guest_hero_copies(profile_id,hero_id,quantity) VALUES($1,$2,1) ON CONFLICT(profile_id,hero_id) DO UPDATE SET quantity=guest_hero_copies.quantity+1`, s.owner, hero)
	return e
}
