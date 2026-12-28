// Package equipmentpg reads loadouts inside the caller's campaign or inventory transaction.
package equipmentpg

import (
	"context"
	"database/sql"

	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
)

// Load returns sql.ErrNoRows for unowned heroes. An owned hero without equipment is not an error.
func Load(ctx context.Context, tx *sql.Tx, owner, heroID string) (equipment.Loadout, error) {
	if heroID == "" {
		return equipment.Loadout{}, sql.ErrNoRows
	}
	loads, err := load(ctx, tx, owner, heroID)
	if err != nil {
		return equipment.Loadout{}, err
	}
	v, ok := loads[heroID]
	if !ok {
		return equipment.Loadout{}, sql.ErrNoRows
	}
	return v, nil
}

// All returns all loadouts in a single query, even for an expanded roster.
func All(ctx context.Context, tx *sql.Tx, owner string) (map[string]equipment.Loadout, error) {
	return load(ctx, tx, owner, "")
}
func load(ctx context.Context, tx *sql.Tx, owner, hero string) (map[string]equipment.Loadout, error) {
	rows, err := tx.QueryContext(ctx, `SELECT h.hero_id,h.equipment_rank,h.equipment_revision,
 COALESCE(e.slot,''),COALESCE(i.instance_id::text,''),COALESCE(i.definition_id,''),COALESCE(i.definition_version,'')
 FROM guest_heroes h LEFT JOIN guest_equipped_items e USING(profile_id,hero_id)
 LEFT JOIN guest_equipment_instances i ON i.profile_id=e.profile_id AND i.instance_id=e.instance_id
 WHERE h.profile_id=$1 AND ($2='' OR h.hero_id=$2) ORDER BY h.hero_id,e.slot`, owner, hero)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	loads := map[string]equipment.Loadout{}
	for rows.Next() {
		var id string
		var rank int
		var revision int64
		var item equipment.Instance
		if err = rows.Scan(&id, &rank, &revision, &item.Slot, &item.InstanceID, &item.DefinitionID, &item.Version); err != nil {
			return nil, err
		}
		v, ok := loads[id]
		if !ok {
			v = equipment.Loadout{Rank: rank, Revision: revision, Items: []equipment.Instance{}}
		}
		if item.InstanceID != "" {
			v.Items = append(v.Items, item)
		}
		loads[id] = v
	}
	return loads, rows.Err()
}
