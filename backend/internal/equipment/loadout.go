// Package equipment contains authoritative loadout values shared by inventory and combat.
package equipment

type Instance struct {
	Slot         string `json:"slot"`
	InstanceID   string `json:"instanceId"`
	DefinitionID string `json:"definitionId"`
	Version      string `json:"definitionVersion"`
}
type Loadout struct {
	Rank     int        `json:"rank"`
	Revision int64      `json:"revision"`
	Items    []Instance `json:"items"`
}
