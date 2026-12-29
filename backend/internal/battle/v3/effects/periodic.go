package effects

import "github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"

// Frozen application keys change only in the last PeriodOrdinal. Earlier
// periodic ancestors remain in the causal path unchanged.
func periodicIntents(t uint32, active []Status) []damage.DamageIntent {
	var out []damage.DamageIntent
	for _, s := range active {
		if s.Definition.Op != Dot || t <= s.Start || t >= s.End || (t-s.Start)%s.Definition.Period != 0 {
			continue
		}
		o := s.Origin
		o.ParentEventID = EventID(s.Origin.Key)
		o.Key.Path[o.Key.PathLen-1].PeriodOrdinal = (t - s.Start) / s.Definition.Period
		out = append(out, damage.DamageIntent{Origin: o, Channel: s.Definition.Channel, CoefficientBPS: s.Definition.CoefficientBPS, Frozen: s.frozen})
	}
	return out
}
