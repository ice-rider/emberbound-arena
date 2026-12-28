// Package progression defines versioned pure transformations of reviewed roster data.
package progression

import (
	"errors"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
)

var ErrLevel = errors.New("level outside progression.v1")

func Scale(base battle.Stats, level int) (battle.Stats, error) {
	if level < 1 || level > 10 {
		return battle.Stats{}, ErrLevel
	}
	// One half-up step from L1; never compound rounded steps. Bounded roster stats fit int64.
	grow := func(n, bps int) int { return int((int64(n)*int64(10000+(level-1)*bps) + 5000) / 10000) }
	base.HP = grow(base.HP, 900)
	base.Attack = grow(base.Attack, 650)
	base.Defense = grow(base.Defense, 600)
	base.Resistance = grow(base.Resistance, 600)
	return base, nil
}
