// Package effects owns the deterministic battle.v3 status/trigger lifecycle.
// Movement, actual skill scheduling, wire replays and persistence are adapters.
package effects

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

const (
	CatalogVersion        = "effects.v1"
	RulesVersion          = "classic-effects-v3"
	ReplayVersion         = "battle.v3"
	RosterVersion         = "roster.v1-shoal.v1-wave2.v1"
	MaxEffects            = 128
	MaxBindings           = 128
	MaxReactionsPerTick   = 256
	MaxReactionsPerBattle = 16384
	maxCatalogBytes       = 1 << 20
)

type Op string

const (
	Modify  Op = "modify"
	Shield  Op = "shield"
	Damage  Op = "damage"
	Dot     Op = "dot"
	Control Op = "control"
	Dispel  Op = "dispel"
	Heal    Op = "heal"
	Energy  Op = "energy"
)

type Trigger string

const (
	BattleStart    Trigger = "battle-start"
	Signature      Trigger = "signature"
	Secondary      Trigger = "secondary"
	DamageResolved Trigger = "damage-resolved"
	HPLoss         Trigger = "hp-loss"
	HPCrossDown    Trigger = "hp-cross-down"
	Knockout       Trigger = "knockout"
)

type SourceDeath string

const (
	Remove  SourceDeath = "remove"
	Persist SourceDeath = "persist"
)

type School string

const (
	Kiln  School = "kiln"
	Tide  School = "tide"
	Fold  School = "fold"
	Vault School = "vault"
)

type Selection string

const (
	Self        Selection = "self"
	LockedEnemy Selection = "locked-enemy"
	AllAllies   Selection = "all-allies"
	AllEnemies  Selection = "all-enemies"
	AllyFront   Selection = "ally-front"
	AllyRear    Selection = "ally-rear"
	EnemyFront  Selection = "enemy-front"
	EnemyRear   Selection = "enemy-rear"
	WoundedAlly Selection = "wounded-ally"
)

type Selector struct {
	Which  Selection
	School School
}
type Definition struct {
	ID             string
	Op             Op
	Selector       Selector
	Priority       uint8
	Group          string
	FactorBPS      int64
	Points         int64
	Channel        damage.Channel
	CoefficientBPS int64
	Ticks          uint32
	Period         uint32
	SourceDeath    SourceDeath
	Dispellable    bool
	Mode           string
	Blocks         string
	Removes        Op
}
type Binding struct {
	ID           string
	Owner        string
	When         Trigger
	Effect       string
	ListenTo     string
	ThresholdBPS int64
}
type Catalog struct {
	groups  []damage.Group
	effects map[string]Definition

	owners map[string][]Binding
	roster map[string]School
}

// snapshot owns all compiled containers for one battle. The public Catalog
// pointer can be replaced by its caller; no such assignment can change an
// existing battle or its target plan provenance. Element types are values.
func (c *Catalog) snapshot() *Catalog {
	out := &Catalog{
		groups:  slices.Clone(c.groups),
		effects: maps.Clone(c.effects),
		owners:  make(map[string][]Binding, len(c.owners)),
		roster:  maps.Clone(c.roster),
	}
	for hero, bindings := range c.owners {
		out.owners[hero] = slices.Clone(bindings)
	}
	return out
}

var idPattern = regexp.MustCompile("^[a-z][a-z0-9-]{0,47}$")

func validSchool(s School) bool { return s == Kiln || s == Tide || s == Fold || s == Vault }
func validID(s string) bool     { return idPattern.MatchString(s) }
func validSelector(s Selector) bool {
	if s.School != "" && !validSchool(s.School) {
		return false
	}
	switch s.Which {
	case Self, LockedEnemy, AllAllies, AllEnemies, AllyFront, AllyRear, EnemyFront, EnemyRear, WoundedAlly:
		return true
	default:
		return false
	}
}
func enemies(s Selection) bool {
	return s == LockedEnemy || s == AllEnemies || s == EnemyFront || s == EnemyRear
}
func statusOp(op Op) bool { return op == Modify || op == Shield || op == Dot || op == Control }
func reactive(t Trigger) bool {
	return t == DamageResolved || t == HPLoss || t == HPCrossDown || t == Knockout
}

// validateDefinition also checks the resolved server-side legacy bridge;
// its selector describes the allowed target side, not a second selection.
func validateDefinition(e Definition, groups map[string]damage.Group, allowBasic bool) error {
	if !validID(e.ID) || e.ID == "basic" && !allowBasic || e.Priority > 100 || !validSelector(e.Selector) {
		return fmt.Errorf("invalid effect %q", e.ID)
	}
	if statusOp(e.Op) && (e.Ticks == 0 || e.Ticks > damage.MaxTick+1 || (e.SourceDeath != Remove && e.SourceDeath != Persist)) {
		return fmt.Errorf("invalid status lifetime %q", e.ID)
	}
	offensive := enemies(e.Selector.Which)
	coeff := e.CoefficientBPS >= 1 && e.CoefficientBPS <= damage.MaxCoefficientBPS
	switch e.Op {
	case Modify:
		if _, ok := groups[e.Group]; !ok || e.FactorBPS < 0 || e.FactorBPS > damage.MaxFactorBPS {
			return fmt.Errorf("invalid modifier")
		}
	case Shield:
		if offensive || e.Points < 1 || e.Points > damage.MaxStat || e.Mode != damage.StrongestSingleHit {
			return fmt.Errorf("invalid shield")
		}
	case Damage, Dot:
		if !offensive || !coeff || (e.Channel != damage.Physical && e.Channel != damage.Arcane) || e.Op == Dot && (e.Period == 0 || e.Period >= e.Ticks) {
			return fmt.Errorf("invalid damage/dot")
		}
	case Control:
		if !offensive || e.Blocks != "signature-start" {
			return fmt.Errorf("invalid control")
		}
	case Dispel:
		if !statusOp(e.Removes) {
			return fmt.Errorf("invalid dispel")
		}
	case Heal:
		if offensive || !coeff {
			return fmt.Errorf("invalid heal")
		}
	case Energy:
		if e.Points == 0 || e.Points > 100 || e.Points < -100 || (e.Points < 0) != offensive {
			return fmt.Errorf("invalid energy")
		}
	default:
		return fmt.Errorf("unknown operation %q", e.Op)
	}
	if e.ID == "basic" && (e.Op != Damage || e.CoefficientBPS != damage.Basis || e.Channel != damage.Physical) {
		return fmt.Errorf("invalid basic attack descriptor")
	}
	return nil
}

func compile(groups []damage.Group, definitions []Definition, bindings []Binding, roster map[string]School) (*Catalog, error) {
	if len(groups) > damage.MaxGroups || len(definitions) < 1 || len(definitions) > MaxEffects || len(bindings) < 1 || len(bindings) > MaxBindings {
		return nil, fmt.Errorf("invalid catalogue size")
	}
	c := &Catalog{groups: slices.Clone(groups), effects: make(map[string]Definition, len(definitions)), owners: make(map[string][]Binding), roster: make(map[string]School, len(roster))}
	gm := make(map[string]damage.Group, len(groups))
	for _, g := range groups {
		if !validID(g.ID) || (g.Stage != damage.Outgoing && g.Stage != damage.Incoming) || (g.Policy != damage.Replace && g.Policy != damage.Stack) || g.MaxStacks < 1 || g.MaxStacks > damage.MaxStacks || g.Policy == damage.Replace && g.MaxStacks != 1 {
			return nil, fmt.Errorf("invalid group %q", g.ID)
		}
		if _, ok := gm[g.ID]; ok {
			return nil, fmt.Errorf("duplicate group")
		}
		gm[g.ID] = g
	}
	for hero, school := range roster {
		if !validID(hero) || !validSchool(school) {
			return nil, fmt.Errorf("invalid pinned roster")
		}
		c.roster[hero] = school
	}
	if len(c.roster) == 0 {
		return nil, fmt.Errorf("empty pinned roster")
	}
	for _, e := range definitions {
		if err := validateDefinition(e, gm, false); err != nil {
			return nil, err
		}
		if _, ok := c.effects[e.ID]; ok {
			return nil, fmt.Errorf("duplicate effect")
		}
		c.effects[e.ID] = e
	}
	edges := make(map[string][]string, len(definitions)+1)
	edges["basic"] = nil
	for _, e := range definitions {
		edges[e.ID] = nil
	}
	ids := make(map[string]bool)
	semantic := make(map[Binding]bool)
	bound := make(map[string]bool)
	for _, b := range bindings {
		_, known := c.roster[b.Owner]
		e, ok := c.effects[b.Effect]
		if !validID(b.ID) || !known || !ok || ids[b.ID] {
			return nil, fmt.Errorf("invalid/duplicate binding %q", b.ID)
		}
		ids[b.ID] = true
		key := b
		key.ID = ""
		if semantic[key] {
			return nil, fmt.Errorf("duplicate semantic binding")
		}
		semantic[key] = true
		bound[b.Effect] = true
		if reactive(b.When) {
			if _, ok := edges[b.ListenTo]; !ok {
				return nil, fmt.Errorf("unknown reaction origin")
			}
			if b.ListenTo != "basic" && c.effects[b.ListenTo].Op != Damage && c.effects[b.ListenTo].Op != Dot {
				return nil, fmt.Errorf("reaction origin cannot deal damage")
			}
			if b.When == HPCrossDown && (b.ThresholdBPS < 1 || b.ThresholdBPS >= damage.Basis) || b.When != HPCrossDown && b.ThresholdBPS != 0 {
				return nil, fmt.Errorf("invalid threshold")
			}
			edges[b.ListenTo] = append(edges[b.ListenTo], b.Effect)
		} else {
			if b.ListenTo != "" || b.ThresholdBPS != 0 {
				return nil, fmt.Errorf("nonreactive binding has trigger fields")
			}
			switch b.When {
			case BattleStart:
				if (e.Op != Modify && e.Op != Shield && e.Op != Control) || e.Selector.Which == LockedEnemy {
					return nil, fmt.Errorf("invalid battle-start effect")
				}
			case Signature, Secondary:
			default:
				return nil, fmt.Errorf("unknown trigger")
			}
		}
		c.owners[b.Owner] = append(c.owners[b.Owner], b)
	}
	if len(bound) != len(c.effects) {
		return nil, fmt.Errorf("unbound effect")
	}
	if err := validateGraph(edges); err != nil {
		return nil, err
	}
	for owner, bs := range c.owners {
		slices.SortFunc(bs, func(a, b Binding) int { return cmp.Compare(a.ID, b.ID) })
		c.owners[owner] = bs
	}
	return c, nil
}

// validateGraph uses an explicit visiting color + memoized longest path.
// Every effect (including an unreachable one and delayed DoT) is checked.
func validateGraph(edges map[string][]string) error {
	visiting := make(map[string]bool)
	memo := make(map[string]int)
	var visit func(string) (int, error)
	visit = func(node string) (int, error) {
		if visiting[node] {
			return 0, fmt.Errorf("reaction cycle")
		}
		if n, ok := memo[node]; ok {
			return n, nil
		}
		visiting[node] = true
		n := 0
		for _, child := range slices.Sorted(slices.Values(edges[node])) {
			k, err := visit(child)
			if err != nil {
				return 0, err
			}
			n = max(n, 1+k)
			if n > damage.MaxDepth {
				return 0, fmt.Errorf("reaction chain too deep")
			}
		}
		visiting[node] = false
		memo[node] = n
		return n, nil
	}
	for _, n := range slices.Sorted(maps.Keys(edges)) {
		if _, err := visit(n); err != nil {
			return err
		}
	}
	return nil
}

// JSON key precheck rejects duplicates which encoding/json otherwise accepts.
// Closed schema has shallow structure; bounded scan rejects nested garbage
// before decoding or allocating unbounded catalogue content.
func checkJSON(raw []byte) error {
	if len(raw) > maxCatalogBytes {
		return fmt.Errorf("catalogue too large")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value func(int) error
	value = func(depth int) error {
		if depth > 8 {
			return fmt.Errorf("catalogue nesting too deep")
		}
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch tok {
		case json.Delim('{'):
			keys := make(map[string]bool)
			for d.More() {
				k, err := d.Token()
				if err != nil {
					return err
				}
				key, ok := k.(string)
				if !ok || keys[key] {
					return fmt.Errorf("duplicate/nonstring key")
				}
				keys[key] = true
				if err = value(depth + 1); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		case json.Delim('['):
			for d.More() {
				if err = value(depth + 1); err != nil {
					return err
				}
			}
			_, err = d.Token()
			return err
		default:
			return nil
		}
	}
	if err := value(0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	return nil
}
func decodeClosed(raw []byte, dest any, fields ...string) error {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return err
	}
	if len(obj) != len(fields) {
		return fmt.Errorf("unknown/missing JSON fields")
	}
	for _, f := range fields {
		v, ok := obj[f]
		if !ok || string(v) == "null" {
			return fmt.Errorf("missing field %q", f)
		}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(dest)
}

// LoadCatalog consumes only an authoritative, pinned roster and the closed
// JSON contract. No scripts, eval, client coefficients, or unknown versions.
func LoadCatalog(raw []byte, roster map[string]School) (*Catalog, error) {
	if err := checkJSON(raw); err != nil {
		return nil, err
	}
	var top struct {
		CatalogVersion, RulesVersion, ReplayVersion, RosterVersion string
		Groups, Effects, Bindings                                  []json.RawMessage
	}
	if err := decodeClosed(raw, &top, "catalogVersion", "rulesVersion", "replayVersion", "rosterVersion", "groups", "effects", "bindings"); err != nil {
		return nil, err
	}
	if top.CatalogVersion != CatalogVersion || top.RulesVersion != RulesVersion || top.ReplayVersion != ReplayVersion || top.RosterVersion != RosterVersion {
		return nil, fmt.Errorf("unsupported catalogue versions")
	}
	if len(top.Groups) > damage.MaxGroups || len(top.Effects) > MaxEffects || len(top.Bindings) > MaxBindings {
		return nil, fmt.Errorf("catalogue bounds exceeded")
	}
	var groups []damage.Group
	for _, r := range top.Groups {
		var g damage.Group
		if err := decodeClosed(r, &g, "id", "stage", "policy", "maxStacks"); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	var effects []Definition
	for _, r := range top.Effects {
		var shape struct {
			Op       Op
			Selector json.RawMessage
		}
		if err := json.Unmarshal(r, &shape); err != nil {
			return nil, err
		}
		common := []string{"id", "op", "selector", "priority"}
		life := []string{"ticks", "sourceDeath", "dispellable"}
		switch shape.Op {
		case Modify:
			common = append(append(common, life...), "group", "factorBps")
		case Shield:
			common = append(append(common, life...), "points", "mode")
		case Dot:
			common = append(append(common, life...), "period", "channel", "coefficientBps")
		case Damage:
			common = append(common, "channel", "coefficientBps")
		case Heal:
			common = append(common, "coefficientBps")
		case Control:
			common = append(append(common, life...), "blocks")
		case Dispel:
			common = append(common, "removes")
		case Energy:
			common = append(common, "points")
		default:
			return nil, fmt.Errorf("unknown effect op")
		}
		var e Definition
		if err := decodeClosed(r, &e, common...); err != nil {
			return nil, err
		}
		selFields := []string{"which"}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(shape.Selector, &keys); err != nil {
			return nil, err
		}
		if _, ok := keys["school"]; ok {
			selFields = append(selFields, "school")
		}
		if err := decodeClosed(shape.Selector, &e.Selector, selFields...); err != nil {
			return nil, err
		}
		if len(selFields) == 2 && !validSchool(e.Selector.School) {
			return nil, fmt.Errorf("invalid school")
		}
		effects = append(effects, e)
	}
	var bindings []Binding
	for _, r := range top.Bindings {
		var shape struct{ When Trigger }
		if err := json.Unmarshal(r, &shape); err != nil {
			return nil, err
		}
		fields := []string{"id", "owner", "when", "effect"}
		if reactive(shape.When) {
			fields = append(fields, "listenTo")
		}
		if shape.When == HPCrossDown {
			fields = append(fields, "thresholdBps")
		}
		var b Binding
		if err := decodeClosed(r, &b, fields...); err != nil {
			return nil, err
		}
		bindings = append(bindings, b)
	}
	return compile(groups, effects, bindings, roster)
}
