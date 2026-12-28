// Package trialcatalog loads the reviewed, immutable roster data at startup.
// Presentation text and art metadata are intentionally not part of this adapter.
package trialcatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const (
	Version = "roster.v1"
	// The catalog's schema, bounds and scenario fixtures are tested under content/catalog/v1.
	// Never silently load a modified balance file under the old replay version.
	rosterDigest    = "dd336337476e8ea2231dbe7376febc18f9d0d049ffd63c8cd668aa681d3256b1"
	maxCatalogBytes = 512 << 10
)

type Stats struct{ HP, Attack, Defense, Resistance, IntervalTicks, RangeBands int }
type Signature struct {
	ID, Effect, Target                                  string
	AttackBps, EnergyPoints, WindupTicks, RecoveryTicks int
}
type Hero struct {
	HeroID, Role, BasicStyle string
	BaseStats                Stats
	Signature                Signature
}

type Catalog struct {
	extension map[string]bool
	wave2     map[string]bool
	heroes    map[string]Hero
	enemies   map[string][trial.TeamSize]trial.Pick
}

func (c Catalog) HasHero(id string) bool      { _, ok := c.heroes[id]; return ok }
func (c Catalog) Hero(id string) (Hero, bool) { h, ok := c.heroes[id]; return h, ok }
func (c Catalog) Defenders(id string) ([trial.TeamSize]trial.Pick, bool) {
	p, ok := c.enemies[id]
	return p, ok
}

func Load(r io.Reader) (Catalog, error) {
	var empty Catalog
	raw, err := io.ReadAll(io.LimitReader(r, maxCatalogBytes+1))
	if err != nil {
		return empty, err
	}
	if len(raw) > maxCatalogBytes {
		return empty, errors.New("battle catalog exceeds size limit")
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != rosterDigest {
		return empty, errors.New("unexpected roster.v1 content digest")
	}
	var data struct {
		CatalogVersion string
		TickMS         int
		Heroes         []Hero
		Encounters     []struct {
			EncounterID string
			Defenders   []trial.Pick
		}
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return empty, err
	}
	if data.CatalogVersion != Version || data.TickMS != 50 || len(data.Heroes) != 10 || len(data.Encounters) != 3 {
		return empty, errors.New("unexpected battle catalog version or shape")
	}
	c := Catalog{heroes: make(map[string]Hero, len(data.Heroes)), enemies: make(map[string][trial.TeamSize]trial.Pick, len(data.Encounters))}
	for _, h := range data.Heroes {
		if h.HeroID == "" || c.HasHero(h.HeroID) || h.BaseStats.HP <= 0 || h.Signature.ID == "" {
			return empty, errors.New("invalid catalog hero")
		}
		c.heroes[h.HeroID] = h
	}
	for _, e := range data.Encounters {
		team, err := trial.CanonicalTeam(e.Defenders, c.HasHero)
		if err != nil {
			return empty, fmt.Errorf("encounter %s: %w", e.EncounterID, err)
		}
		if _, ok := c.enemies[e.EncounterID]; ok || e.EncounterID == "" {
			return empty, errors.New("invalid catalog encounter ID")
		}
		c.enemies[e.EncounterID] = team
	}
	return c, nil
}
