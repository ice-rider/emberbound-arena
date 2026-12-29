// Package roster adapts immutable, digest-verified existing server content to
// the isolated v3 world. It owns no HTTP or profile data and accepts no client
// stat values. The existing trialcatalog and v2 runtime are unchanged.
package roster

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/world"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

const maxBytes = 512 << 10

type Roster struct {
	catalog trialcatalog.Catalog
	schools map[string]effects.School
}

func bounded(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, fmt.Errorf("missing roster input")
	}
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBytes {
		return nil, fmt.Errorf("roster input too large")
	}
	return b, nil
}

// Load uses existing digest verifiers for all three canonical content files,
// then extracts schools from the identical accepted bytes. School data is not
// guessed from faction names, roles or a second independently mutable table.
func Load(starters, shoal, wave2 io.Reader) (*Roster, error) {
	s, err := bounded(starters)
	if err != nil {
		return nil, err
	}
	r, err := bounded(shoal)
	if err != nil {
		return nil, err
	}
	w, err := bounded(wave2)
	if err != nil {
		return nil, err
	}
	c, err := trialcatalog.Load(bytes.NewReader(s))
	if err != nil {
		return nil, err
	}
	c, _, err = c.WithRecruits(bytes.NewReader(r))
	if err != nil {
		return nil, err
	}
	c, err = c.WithWave2(bytes.NewReader(w))
	if err != nil {
		return nil, err
	}
	schools := make(map[string]effects.School, 20)
	for i, raw := range [][]byte{s, r, w} {
		var doc struct {
			Heroes, Recruits []struct {
				HeroID string
				School effects.School
			}
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, err
		}
		heroes := doc.Heroes
		if i == 1 {
			heroes = doc.Recruits
		}
		if len(heroes) != []int{10, 3, 7}[i] {
			return nil, fmt.Errorf("unexpected school catalogue count")
		}
		for _, h := range heroes {
			switch h.School {
			case effects.Kiln, effects.Tide, effects.Fold, effects.Vault:
			default:
				return nil, fmt.Errorf("unknown school")
			}
			if _, ok := schools[h.HeroID]; ok || !c.HasHero(h.HeroID) {
				return nil, fmt.Errorf("ambiguous canonical school identity")
			}
			schools[h.HeroID] = h.School
		}
	}
	return &Roster{catalog: c, schools: schools}, nil
}
func (r *Roster) Schools() map[string]effects.School { return maps.Clone(r.schools) }
func (r *Roster) IDs() []string                      { return slices.Sorted(maps.Keys(r.schools)) }
func (r *Roster) HasHero(id string) bool             { return r.catalog.HasHero(id) }

// Resolve validates selected IDs/slots, then supplies the original server
// base stats, signature, role and school. The secondaries map belongs to the
// approved v3 kit manifest; it is not a field in a user request.
func (r *Roster) Resolve(attackers, defenders [trial.TeamSize]trial.Pick, secondaries map[string]world.SecondarySkill) ([]world.Loadout, error) {
	for hero := range secondaries {
		if !r.HasHero(hero) {
			return nil, fmt.Errorf("unknown secondary owner")
		}
	}
	var out []world.Loadout
	for side, picks := range [2][trial.TeamSize]trial.Pick{attackers, defenders} {
		team, err := trial.CanonicalTeam(picks[:], r.HasHero)
		if err != nil {
			return nil, err
		}
		prefix := "a"
		if side == 1 {
			prefix = "d"
		}
		for _, pick := range team {
			h, ok := r.catalog.Hero(pick.HeroID)
			if !ok {
				return nil, trial.ErrHero
			}
			st := h.BaseStats
			load := world.Loadout{Actor: effects.Actor{Fighter: damage.Fighter{ID: prefix + "." + h.HeroID,
				Slot: damage.Slot{Side: damage.Side(side), Number: uint8(pick.Slot)}, HP: int64(st.HP), MaxHP: int64(st.HP), Attack: int64(st.Attack), Defense: int64(st.Defense), Resistance: int64(st.Resistance)},
				HeroID: h.HeroID, School: r.schools[h.HeroID]}, Role: h.Role, IntervalTicks: uint32(st.IntervalTicks), RangeBands: uint8(st.RangeBands), Signature: world.Signature(h.Signature)}
			if secondary, ok := secondaries[h.HeroID]; ok {
				load.Secondary = &secondary
			}
			out = append(out, load)
		}
	}
	return out, nil
}

// BaselineCatalog converts only genuinely expressible row signatures from
// the actual immutable roster. It contains real damage/heal abilities,
// never dummy/no-op effects to bypass the accepted minItems contract.
// Production's first enhanced slice must load the separately reviewed kit
// catalogue instead; this is an authoritative baseline for verification.
func (r *Roster) BaselineCatalog() (*effects.Catalog, error) {
	type effectWire struct {
		ID       string     `json:"id"`
		Op       effects.Op `json:"op"`
		Selector struct {
			Which effects.Selection `json:"which"`
		} `json:"selector"`
		Priority       uint8          `json:"priority"`
		Channel        damage.Channel `json:"channel,omitempty"`
		CoefficientBPS int64          `json:"coefficientBps"`
	}
	type bindingWire struct {
		ID     string          `json:"id"`
		Owner  string          `json:"owner"`
		When   effects.Trigger `json:"when"`
		Effect string          `json:"effect"`
	}
	var es []effectWire
	var bs []bindingWire
	for _, hero := range r.IDs() {
		h, _ := r.catalog.Hero(hero)
		e, ok := world.MigratableSignature(world.Signature(h.Signature))
		if !ok {
			continue
		}
		wire := effectWire{ID: "classic-" + h.Signature.ID + "-row", Op: e.Op, Priority: e.Priority, Channel: e.Channel, CoefficientBPS: e.CoefficientBPS}
		wire.Selector.Which = e.Selector.Which
		es = append(es, wire)
		bs = append(bs, bindingWire{ID: "classic-" + h.Signature.ID + "-release", Owner: hero, When: effects.Signature, Effect: wire.ID})
	}
	raw, err := json.Marshal(map[string]any{"catalogVersion": effects.CatalogVersion, "rulesVersion": effects.RulesVersion, "replayVersion": effects.ReplayVersion,
		"rosterVersion": effects.RosterVersion, "groups": []any{}, "effects": es, "bindings": bs})
	if err != nil {
		return nil, err
	}
	return effects.LoadCatalog(raw, r.Schools())
}
