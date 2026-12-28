package equipment

import (
	"errors"
	"fmt"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/progression"
)

func inBounds(s battle.Stats) bool {
	return s.HP >= 1 && s.HP <= 1000000 && s.Attack >= 1 && s.Attack <= 1000000 && s.Defense >= 0 && s.Defense <= 1000000 && s.Resistance >= 0 && s.Resistance <= 1000000 && s.IntervalTicks >= 4 && s.IntervalTicks <= 1800 && s.RangeBands >= 1 && s.RangeBands <= 3
}

// Project receives immutable L1 stats and a server-resolved owner's loadout. There
// is no dependency on previously projected stats: re-equipping never compounds.
func (r Rules) Project(base battle.Stats, role string, level int, gear Loadout) (battle.Stats, error) {
	var zero battle.Stats
	if !inBounds(base) {
		return zero, errors.New("invalid base stats")
	}
	scaled, err := progression.Scale(base, level)
	if err != nil {
		return zero, err
	}
	_, ok := r.roleClass(role)
	if !ok {
		return zero, fmt.Errorf("unknown role %q", role)
	}
	if gear.Revision < 0 || gear.Rank < 0 || gear.Rank >= len(r.Ranks) || level < r.Ranks[gear.Rank].MinLevel {
		return zero, errors.New("invalid rank, level or revision")
	}
	rank := r.Ranks[gear.Rank]
	if len(gear.Items) > len(rank.OpenedSlots) {
		return zero, errors.New("too many equipped items")
	}
	slots := map[string]bool{}
	instances := map[string]bool{}
	delta := map[string]int{}
	for _, inst := range gear.Items {
		item, exists := r.item(inst.DefinitionID)
		if !exists || inst.Version != Version || inst.InstanceID == "" || instances[inst.InstanceID] || slots[inst.Slot] || !r.Compatible(inst.DefinitionID, inst.Slot, role, gear.Rank) {
			return zero, fmt.Errorf("invalid equipment in slot %q", inst.Slot)
		}
		slots[inst.Slot], instances[inst.InstanceID] = true, true
		for name, bps := range item.Bps {
			delta[name] += bps
		}
	}
	adjust := func(name string, n int) int {
		bounds := r.CapsBps[name]
		bps := min(bounds[1], max(bounds[0], delta[name]))
		return int((int64(n)*int64(10000+bps) + 5000) / 10000)
	}
	scaled.HP = adjust("hp", scaled.HP)
	scaled.Attack = adjust("attack", scaled.Attack)
	scaled.Defense = adjust("defense", scaled.Defense)
	scaled.Resistance = adjust("resistance", scaled.Resistance)
	scaled.IntervalTicks = adjust("intervalTicks", scaled.IntervalTicks)
	if !inBounds(scaled) {
		return zero, errors.New("resolved stats exceed battle bounds")
	}
	return scaled, nil
}
