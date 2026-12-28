package trialcatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"

	"github.com/ice-rider/emberbound-arena/backend/internal/recruitment"
)

const recruitmentDigest = "ca5580910cac74d611d142af979c256b86b5574a35f5db00513720d7f0c3b3ca"
const ExtendedVersion = "roster.v1-shoal.v1"

// WithRecruits returns a separate catalog. Anonymous trials still reference
// the original ten fighters and archived replays retain the catalog they used.
func (c Catalog) WithRecruits(r io.Reader) (Catalog, recruitment.Rules, error) {
	var p struct {
		PoolVersion string
		recruitment.Rules
		Recruits []Hero
	}
	var no Catalog
	var none recruitment.Rules
	b, e := io.ReadAll(io.LimitReader(r, maxCatalogBytes+1))
	if e != nil {
		return no, none, e
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != recruitmentDigest {
		return no, none, errors.New("unexpected shoal.v1 content digest")
	}
	if e = json.Unmarshal(b, &p); e != nil {
		return no, none, e
	}
	if p.PoolVersion != recruitment.Version || len(p.Recruits) != 3 || len(p.Weights) != 3 {
		return no, none, errors.New("unexpected recruitment catalog")
	}
	result := Catalog{heroes: maps.Clone(c.heroes), enemies: c.enemies, extension: map[string]bool{}}
	for _, h := range p.Recruits {
		if c.HasHero(h.HeroID) {
			return no, none, errors.New("recruit shadows starter")
		}
		result.heroes[h.HeroID] = h
		result.extension[h.HeroID] = true
	}
	return result, p.Rules, nil
}
func (c Catalog) IsRecruit(id string) bool { return c.extension[id] }
