// Package inventory is the application boundary for earned items, loadouts and personal copies.
package inventory

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

const Version = "equipment.v1"

var (
	ErrUnknown  = errors.New("resource not owned")
	ErrStale    = errors.New("state no longer matches request")
	ErrSlot     = errors.New("incompatible item or slot")
	ErrEquipped = errors.New("item already worn by another hero")
	ErrRecipe   = errors.New("ascension not available")
	ErrChoice   = errors.New("starter choice unavailable")
	ErrState    = errors.New("invalid data")
)

type Definition struct {
	ID, Slot, NodeID string
	Classes          []string
	MinRank          int
}
type Recipe struct {
	Rank, MinLevel, Copies int
	OpenedSlots            []string
}
type Rules struct {
	EquipmentVersion  string
	Slots             []string
	Items             []Definition
	Ranks             []Recipe
	Classes           map[string][]string
	StarterCopyChoice struct{ EligibleHeroIDs []string }
}

func Parse(r io.Reader) (Rules, error) {
	var s Rules
	b, err := io.ReadAll(io.LimitReader(r, 128<<10))
	if err != nil {
		return s, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != "e5e48996675a9f2313dae0a02a28e0ad08cbcbe88ba83b271cd8490e2c46c51c" {
		return s, ErrState
	}
	err = json.Unmarshal(b, &s)
	return s, err
}
func (s Rules) Compatible(def, slot, role string, rank int) bool {
	if rank < 0 || rank >= len(s.Ranks) || !slices.Contains(s.Ranks[rank].OpenedSlots, slot) {
		return false
	}
	for _, d := range s.Items {
		if d.ID == def && d.Slot == slot && rank >= d.MinRank {
			for _, c := range d.Classes {
				if slices.Contains(s.Classes[c], role) {
					return true
				}
			}
		}
	}
	return false
}
