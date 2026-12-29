// Package kits loads the reviewed first enhanced Classic v3 training slice.
// The catalogue and presentation/schedule manifest are authoritative server
// content. Transport may select allowed hero IDs only; no client can override
// effect coefficients, skill timings or the allowed roster.
package kits

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/roster"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/world"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const (
	KitVersion      = "starter-kits.v1"
	EffectsSHA256   = "e727c2f22a89c58812a300a238abb950255d8911a4308f415d76418374c116d4"
	ManifestSHA256  = "819897aa0315bee1b63fd12f8c6e532bf3cd739dea5a40089b82b343a69c4340"
	maxContentBytes = 256 << 10
)

type Presentation struct {
	SkillID     string   `json:"skillId"`
	Display     string   `json:"display"`
	Description string   `json:"description"`
	StatusLabel string   `json:"statusLabel"`
	BindingIDs  []string `json:"bindingIds"`
}
type SecondaryManifest struct {
	Presentation
	FirstReadyTick uint32 `json:"firstReadyTick"`
	CooldownTicks  uint32 `json:"cooldownTicks"`
	WindupTicks    uint32 `json:"windupTicks"`
	RecoveryTicks  uint32 `json:"recoveryTicks"`
}
type HeroKit struct {
	HeroID      string            `json:"heroId"`
	SignatureID string            `json:"signatureId"`
	Secondary   SecondaryManifest `json:"secondary"`
	Passive     Presentation      `json:"passive"`
}
type BaselinePrimary struct {
	HeroID      string `json:"heroId"`
	SignatureID string `json:"signatureId"`
	BindingID   string `json:"bindingId"`
}
type Manifest struct {
	KitVersion       string            `json:"kitVersion"`
	CatalogVersion   string            `json:"catalogVersion"`
	RulesVersion     string            `json:"rulesVersion"`
	ReplayVersion    string            `json:"replayVersion"`
	RosterVersion    string            `json:"rosterVersion"`
	EffectsSHA256    string            `json:"effectsSHA256"`
	AllowedHeroIDs   []string          `json:"allowedHeroIds"`
	BaselineAuthored []BaselinePrimary `json:"baselineAuthored"`
	Kits             []HeroKit         `json:"kits"`
}

type Catalog struct {
	effects     *effects.Catalog
	manifest    Manifest
	secondaries map[string]world.SecondarySkill
}

func (c *Catalog) Version() string { return c.manifest.KitVersion }
func (c *Catalog) Digests() (effectsSHA256, manifestSHA256 string) {
	return EffectsSHA256, ManifestSHA256
}

// The definitions are immutable, but an external caller can assign through
// an exported pointer. Return a separate outer value, not the pinned owner.
func (c *Catalog) Effects() *effects.Catalog                    { clone := *c.effects; return &clone }
func (c *Catalog) Secondaries() map[string]world.SecondarySkill { return maps.Clone(c.secondaries) }
func (c *Catalog) AllowedIDs() []string                         { return slices.Clone(c.manifest.AllowedHeroIDs) }
func (c *Catalog) HasHero(id string) bool {
	_, ok := slices.BinarySearch(c.manifest.AllowedHeroIDs, id)
	return ok
}
func (c *Catalog) Manifest() Manifest {
	m := c.manifest
	m.AllowedHeroIDs = slices.Clone(m.AllowedHeroIDs)
	m.BaselineAuthored = slices.Clone(m.BaselineAuthored)
	m.Kits = slices.Clone(m.Kits)
	for i := range m.Kits {
		m.Kits[i].Secondary.BindingIDs = slices.Clone(m.Kits[i].Secondary.BindingIDs)
		m.Kits[i].Passive.BindingIDs = slices.Clone(m.Kits[i].Passive.BindingIDs)
	}
	return m
}

func readPinned(input io.Reader, expected string) ([]byte, error) {
	if input == nil {
		return nil, fmt.Errorf("missing kit content")
	}
	raw, err := io.ReadAll(io.LimitReader(input, maxContentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxContentBytes || fmt.Sprintf("%x", sha256.Sum256(raw)) != expected {
		return nil, fmt.Errorf("unreviewed kit content digest")
	}
	return raw, nil
}

// Load accepts only the exact reviewed pair. Its subsequent semantic checks
// also link skill identities and bindings to the canonical resolved roster.
func Load(effectReader, manifestReader io.Reader, r *roster.Roster) (*Catalog, error) {
	if r == nil {
		return nil, fmt.Errorf("missing canonical roster")
	}
	rawEffects, err := readPinned(effectReader, EffectsSHA256)
	if err != nil {
		return nil, err
	}
	rawManifest, err := readPinned(manifestReader, ManifestSHA256)
	if err != nil {
		return nil, err
	}
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(rawManifest))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("trailing kit manifest data")
	}
	c, err := effects.LoadCatalog(rawEffects, r.Schools())
	if err != nil {
		return nil, err
	}
	s, err := validateManifest(m, rawEffects, r, c)
	if err != nil {
		return nil, err
	}
	return &Catalog{effects: c, manifest: m, secondaries: s}, nil
}

type bindingWire struct {
	ID    string          `json:"id"`
	Owner string          `json:"owner"`
	When  effects.Trigger `json:"when"`
}

var idPattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")

func validPresentation(p Presentation) bool {
	return idPattern.MatchString(p.SkillID) && p.SkillID != "basic" &&
		strings.TrimSpace(p.Display) != "" && strings.TrimSpace(p.Description) != "" &&
		strings.TrimSpace(p.StatusLabel) != "" && len(p.BindingIDs) >= 1 && len(p.BindingIDs) <= 2
}
func picks(ids []string) [trial.TeamSize]trial.Pick {
	var out [trial.TeamSize]trial.Pick
	for i, id := range ids {
		out[i] = trial.Pick{Slot: i + 1, HeroID: id}
	}
	return out
}

func validateManifest(m Manifest, rawEffects []byte, r *roster.Roster, c *effects.Catalog) (map[string]world.SecondarySkill, error) {
	if m.KitVersion != KitVersion || m.CatalogVersion != effects.CatalogVersion || m.RulesVersion != effects.RulesVersion ||
		m.ReplayVersion != effects.ReplayVersion || m.RosterVersion != effects.RosterVersion ||
		m.EffectsSHA256 != fmt.Sprintf("%x", sha256.Sum256(rawEffects)) ||
		len(m.AllowedHeroIDs) != 2*trial.TeamSize || len(m.Kits) != 4 || len(m.BaselineAuthored) != 2 {
		return nil, fmt.Errorf("wrong kit versions, digest or approved slice sizes")
	}
	allowed := make(map[string]bool, len(m.AllowedHeroIDs))
	if !slices.IsSorted(m.AllowedHeroIDs) {
		return nil, fmt.Errorf("unsorted hero IDs")
	}
	for _, id := range m.AllowedHeroIDs {
		if allowed[id] || !r.HasHero(id) {
			return nil, fmt.Errorf("invalid allowed hero %q", id)
		}
		allowed[id] = true
	}
	loadouts, err := r.Resolve(picks(m.AllowedHeroIDs[:trial.TeamSize]), picks(m.AllowedHeroIDs[trial.TeamSize:]), nil)
	if err != nil {
		return nil, err
	}
	signatures := make(map[string]world.Signature, len(loadouts))
	skillIDs := make(map[string]bool)
	for _, l := range loadouts {
		signatures[l.Actor.HeroID] = l.Signature
		skillIDs[l.Signature.ID] = true
	}
	var wire struct {
		Bindings []bindingWire `json:"bindings"`
	}
	// Full JSON validation happens first in effects.LoadCatalog. This view
	// only cross-checks the presentation/schedule references against it.
	if err := json.Unmarshal(rawEffects, &wire); err != nil {
		return nil, err
	}
	bindings := make(map[string]bindingWire, len(wire.Bindings))
	for _, b := range wire.Bindings {
		bindings[b.ID] = b
	}
	claimed := make(map[string]bool)
	claim := func(id, owner string, primary bool, secondary bool) bool {
		b, ok := bindings[id]
		if !ok || b.Owner != owner || claimed[id] {
			return false
		}
		switch {
		case primary:
			if b.When != effects.Signature {
				return false
			}
		case secondary:
			if b.When != effects.Secondary {
				return false
			}
		default:
			if b.When == effects.Secondary || b.When == effects.Signature {
				return false
			}
		}
		claimed[id] = true
		return true
	}
	migrated := map[string]bool{}
	for _, b := range m.BaselineAuthored {
		sig, ok := signatures[b.HeroID]
		defs := c.TriggeredDefinitions(b.HeroID, effects.Signature)
		if !ok || sig.ID != b.SignatureID || migrated[b.HeroID] || len(defs) != 1 ||
			!world.EquivalentSignature(sig, defs[0]) || !claim(b.BindingID, b.HeroID, true, false) {
			return nil, fmt.Errorf("invalid authored baseline %q", b.HeroID)
		}
		migrated[b.HeroID] = true
	}
	for hero := range allowed {
		if !migrated[hero] && len(c.TriggeredDefinitions(hero, effects.Signature)) != 0 {
			return nil, fmt.Errorf("duplicate direct/author primary %q", hero)
		}
	}
	second := make(map[string]world.SecondarySkill, len(m.Kits))
	for _, k := range m.Kits {
		sig, ok := signatures[k.HeroID]
		_, duplicate := second[k.HeroID]
		if !ok || duplicate || sig.ID != k.SignatureID || !validPresentation(k.Secondary.Presentation) ||
			!validPresentation(k.Passive) || skillIDs[k.Secondary.SkillID] || skillIDs[k.Passive.SkillID] ||
			k.Secondary.SkillID == k.Passive.SkillID {
			return nil, fmt.Errorf("invalid kit %q", k.HeroID)
		}
		skillIDs[k.Secondary.SkillID] = true
		skillIDs[k.Passive.SkillID] = true
		for _, b := range k.Secondary.BindingIDs {
			if !claim(b, k.HeroID, false, true) {
				return nil, fmt.Errorf("invalid secondary binding %q", b)
			}
		}
		for _, b := range k.Passive.BindingIDs {
			if !claim(b, k.HeroID, false, false) {
				return nil, fmt.Errorf("invalid passive binding %q", b)
			}
		}
		s := k.Secondary
		if s.FirstReadyTick < 1 || s.FirstReadyTick >= s.CooldownTicks || s.CooldownTicks > 1800 ||
			s.WindupTicks < 1 || s.WindupTicks > 120 || s.RecoveryTicks < 1 || s.RecoveryTicks > 120 ||
			s.WindupTicks+s.RecoveryTicks >= s.CooldownTicks {
			return nil, fmt.Errorf("invalid secondary schedule %q", k.HeroID)
		}
		if len(c.TriggeredDefinitions(k.HeroID, effects.Secondary)) != len(s.BindingIDs) {
			return nil, fmt.Errorf("wrong secondary bindings %q", k.HeroID)
		}
		second[k.HeroID] = world.SecondarySkill{ID: s.SkillID, FirstReady: s.FirstReadyTick, Cooldown: s.CooldownTicks, Windup: s.WindupTicks, Recovery: s.RecoveryTicks}
	}
	if len(claimed) != len(bindings) {
		return nil, fmt.Errorf("unclaimed authored kit binding")
	}
	return second, nil
}
