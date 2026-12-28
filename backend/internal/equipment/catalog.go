package equipment

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
)

const Version = "equipment.v1"

type Definition struct {
	ID, Slot, NodeID string
	Bps              map[string]int
	Classes          []string
	MinRank          int
}
type Recipe struct {
	Rank, MinLevel, Copies int
	OpenedSlots            []string
}
type Rules struct {
	EquipmentVersion, RosterVersion, ProgressionVersion, RulesVersion string
	CapsBps                                                           map[string][2]int
	Slots                                                             []string
	Items                                                             []Definition
	Ranks                                                             []Recipe
	Classes                                                           map[string][]string
	StarterCopyChoice                                                 struct{ EligibleHeroIDs []string }
}

// ReadRules pins the immutable data used by both equip commands and battle projection.
func ReadRules(r io.Reader) (Rules, error) {
	var s Rules
	b, err := io.ReadAll(io.LimitReader(r, (128<<10)+1))
	if err != nil {
		return s, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != "e5e48996675a9f2313dae0a02a28e0ad08cbcbe88ba83b271cd8490e2c46c51c" {
		return s, errors.New("incorrect equipment.v1 digest")
	}
	if err = json.Unmarshal(b, &s); err != nil {
		return Rules{}, err
	}
	if s.EquipmentVersion != Version || s.RulesVersion != battle.RulesVersionV2 || s.RosterVersion != "roster.v1" || s.ProgressionVersion != "progression.v1" {
		return Rules{}, errors.New("invalid equipment dependencies")
	}
	return s, nil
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

func (r Rules) roleClass(role string) (string, bool) {
	for class, roles := range r.Classes {
		if slices.Contains(roles, role) {
			return class, true
		}
	}
	return "", false
}
func (r Rules) item(id string) (Definition, bool) {
	for _, d := range r.Items {
		if id == d.ID {
			return d, true
		}
	}
	return Definition{}, false
}
