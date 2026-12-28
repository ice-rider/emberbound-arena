// Package inventory handles earned items, loadouts and personal copies.
package inventory

import (
	"errors"
	"io"

	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
)

const Version = equipment.Version

var (
	ErrUnknown  = errors.New("resource not owned")
	ErrStale    = errors.New("state no longer matches request")
	ErrSlot     = errors.New("incompatible item or slot")
	ErrEquipped = errors.New("item already worn by another hero")
	ErrRecipe   = errors.New("ascension not available")
	ErrChoice   = errors.New("starter choice unavailable")
	ErrState    = errors.New("invalid data")
)

type Rules = equipment.Rules
type Definition = equipment.Definition
type Recipe = equipment.Recipe

func Parse(r io.Reader) (Rules, error) { return equipment.ReadRules(r) }
