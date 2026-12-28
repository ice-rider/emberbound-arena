package heroupgrade

import (
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/progression"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

// CatalogStats uses the same base roster and growth function used by combat resolution.
func CatalogStats(c trialcatalog.Catalog) StatsAt {
	return func(hero string, level int) (battle.Stats, error) {
		h, ok := c.Hero(hero)
		if !ok {
			return battle.Stats{}, ErrState
		}
		return progression.Scale(battle.Stats(h.BaseStats), level)
	}
}
