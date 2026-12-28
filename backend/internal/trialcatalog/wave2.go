package trialcatalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
)

const ExtendedWave2Version = "roster.v1-shoal.v1-wave2.v1"
const wave2Digest = "0cf121117ac8b12a23b60e1f604fa750cf64bae10543721089599d88ba4c0f90"

// WithWave2 derives a private, detached catalog from the 13 owned-catalog definitions.
// It intentionally does not grant, edit or tag any additional hero as a recruit.
func (c Catalog) WithWave2(r io.Reader) (Catalog, error) {
	var zero Catalog
	if len(c.heroes) != 13 || len(c.extension) != 3 {
		return zero, errors.New("wave2 requires unmodified roster plus shoal")
	}
	b, e := io.ReadAll(io.LimitReader(r, maxCatalogBytes+1))
	if e != nil {
		return zero, e
	}
	sum := sha256.Sum256(b)
	if len(b) > maxCatalogBytes || hex.EncodeToString(sum[:]) != wave2Digest {
		return zero, errors.New("unexpected wave2.v1 digest")
	}
	var data struct {
		ExtensionVersion, CatalogVersion, BaseCatalogVersion string
		TickMS                                               int
		Heroes                                               []Hero
	}
	if e = json.Unmarshal(b, &data); e != nil {
		return zero, e
	}
	if data.ExtensionVersion != "wave2.v1" || data.CatalogVersion != ExtendedWave2Version || data.BaseCatalogVersion != ExtendedVersion || data.TickMS != 50 || len(data.Heroes) != 7 {
		return zero, errors.New("unexpected wave2.v1 shape")
	}
	result := Catalog{heroes: maps.Clone(c.heroes), enemies: c.enemies, extension: maps.Clone(c.extension), wave2: map[string]bool{}}
	for _, h := range data.Heroes {
		if h.HeroID == "" || result.HasHero(h.HeroID) || h.Signature.ID == "" {
			return zero, errors.New("wave2 hero shadows existing hero")
		}
		result.heroes[h.HeroID] = h
		result.wave2[h.HeroID] = true
	}
	return result, nil
}

// IsWave2 reports only the seven isolated definitions and never a starter or live Shoal recruit.
func (c Catalog) IsWave2(id string) bool { return c.wave2[id] }
func (c Catalog) HasWave2() bool         { return len(c.wave2) == 7 }
