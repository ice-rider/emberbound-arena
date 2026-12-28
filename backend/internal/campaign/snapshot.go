package campaign

import (
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
)

// Owned describes one selected user's durable hero as seen inside the battle transaction.
type Owned struct {
	Level   int               `json:"level"`
	Loadout equipment.Loadout `json:"loadout"`
}

// Snapshot never crosses the public HTTP boundary. Rules, seed, abilities,
// formation and resolved stats are captured before simulation; public replays
// are still read directly from the previously stored immutable response bytes.
type Snapshot struct {
	Format             string                `json:"format"`
	BattleID           string                `json:"battleId"`
	EncounterID        string                `json:"encounterId"`
	Seed               string                `json:"seed"`
	RulesVersion       string                `json:"rulesVersion"`
	ProgressionVersion string                `json:"progressionVersion"`
	EquipmentVersion   string                `json:"equipmentVersion"`
	CatalogVersions    []string              `json:"catalogVersions"`
	Attackers          map[string]Owned      `json:"attackers"`
	Fighters           []battle.SkillLoadout `json:"fighters"`
}
