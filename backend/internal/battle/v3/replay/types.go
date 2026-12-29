// Package replay projects authoritative v3 state/events into a versioned,
// presentation-only JSON contract. It never simulates or calculates damage.
package replay

import "github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"

const (
	Version        = effects.ReplayVersion
	RulesVersion   = effects.RulesVersion
	CatalogVersion = effects.RosterVersion
	EffectsVersion = effects.CatalogVersion
)

type Position struct {
	X int `json:"x"`
	Y int `json:"y"`
}
type InitialFighter struct {
	FighterID     string         `json:"fighterId"`
	HeroID        string         `json:"heroId"`
	School        effects.School `json:"school"`
	Role          string         `json:"role"`
	SignatureID   string         `json:"signatureId"`
	SecondaryID   string         `json:"secondaryId"`
	Side          string         `json:"side"`
	Slot          uint8          `json:"slot"`
	HP            int64          `json:"hp"`
	MaxHP         int64          `json:"maxHp"`
	Energy        int64          `json:"energy"`
	MaxEnergy     int64          `json:"maxEnergy"`
	Attack        int64          `json:"attack"`
	Defense       int64          `json:"defense"`
	Resistance    int64          `json:"resistance"`
	IntervalTicks uint32         `json:"intervalTicks"`
	RangeBands    uint8          `json:"rangeBands"`
	Position      Position       `json:"position"`
}

// Only public data-version provenance. No private entropy, mutable profile,
// loadout, ownership, or reward state is included.
type CatalogSnapshot struct {
	RosterSHA256    string `json:"rosterSha256"`
	ShoalSHA256     string `json:"shoalSha256"`
	Wave2SHA256     string `json:"wave2Sha256"`
	EffectsSHA256   string `json:"effectsSha256"`
	AdapterVersion  string `json:"adapterVersion"`
	WorldVersion    string `json:"worldVersion"`
	ScheduleVersion string `json:"scheduleVersion"`
	ScheduleSHA256  string `json:"scheduleSha256"`
}

type Result struct {
	ContractVersion string           `json:"contractVersion"`
	BattleID        string           `json:"battleId"`
	RulesVersion    string           `json:"rulesVersion"`
	CatalogVersion  string           `json:"catalogVersion"`
	EffectsVersion  string           `json:"effectsVersion"`
	SnapshotID      string           `json:"snapshotId"`
	CatalogSnapshot CatalogSnapshot  `json:"catalogSnapshot"`
	TickMS          int              `json:"tickMs"`
	EndTick         uint32           `json:"endTick"`
	InitialFighters []InitialFighter `json:"initialFighters"`
	Events          []Event          `json:"events"`
	Outcome         string           `json:"outcome"`
	Reason          string           `json:"reason"`
}

// Data is an output-only tagged payload selected by Kind. A stream's Seq is
// the display row index; a semantic origin/application ID can occur on more
// than one lifecycle event without ambiguous row identity.
type Event struct {
	Seq  int    `json:"seq"`
	Tick uint32 `json:"tick"`
	Kind string `json:"kind"`
	Data any    `json:"data"`
}

type Origin struct {
	OriginID       string `json:"originId"`
	RootID         string `json:"rootId"`
	ParentOriginID string `json:"parentOriginId"`
	SourceID       string `json:"sourceId"`
	TargetID       string `json:"targetId"`
	SkillID        string `json:"skillId"`
	EffectID       string `json:"effectId"`
	TokenKind      string `json:"tokenKind"`
	BindingID      string `json:"bindingId"`
	Depth          uint8  `json:"depth"`
	PeriodOrdinal  uint32 `json:"periodOrdinal"`
}
type ModifierProof struct {
	OriginID  string `json:"originId"`
	SourceID  string `json:"sourceId"`
	TargetID  string `json:"targetId"`
	SkillID   string `json:"skillId"`
	EffectID  string `json:"effectId"`
	GroupID   string `json:"groupId"`
	FactorBPS int64  `json:"factorBps"`
	StartTick uint32 `json:"startTick"`
	EndTick   uint32 `json:"endTick"`
}
type ShieldProof struct {
	OriginID string `json:"originId"`
	SourceID string `json:"sourceId"`
	TargetID string `json:"targetId"`
	SkillID  string `json:"skillId"`
	EffectID string `json:"effectId"`
	Points   int64  `json:"points"`
}
type DamageProof struct {
	Origin         Origin          `json:"origin"`
	Channel        string          `json:"channel"`
	Attack         int64           `json:"attack"`
	CoefficientBPS int64           `json:"coefficientBps"`
	Mitigation     int64           `json:"mitigation"`
	Outgoing       []ModifierProof `json:"outgoing"`
	Incoming       []ModifierProof `json:"incoming"`
	FrozenOriginID string          `json:"frozenOriginId"`
	Unshielded     int64           `json:"unshielded"`
	Shield         *ShieldProof    `json:"shield"`
	Absorbed       int64           `json:"absorbed"`
	HPIntent       int64           `json:"hpIntent"`
	ActualLoss     int64           `json:"actualLoss"`
}
type HealProof struct {
	Origin         Origin `json:"origin"`
	Attack         int64  `json:"attack"`
	CoefficientBPS int64  `json:"coefficientBps"`
	Amount         int64  `json:"amount"`
}
type HPSettlement struct {
	TargetID            string `json:"targetId"`
	Before              int64  `json:"before"`
	After               int64  `json:"after"`
	Damage              int64  `json:"damage"`
	Heal                int64  `json:"heal"`
	Knockout            bool   `json:"knockout"`
	PrimaryLossOriginID string `json:"primaryLossOriginId"`
}
type StatusChange struct {
	Origin         Origin `json:"origin"`
	Transition     string `json:"transition"`
	Reason         string `json:"reason"`
	Op             string `json:"op"`
	Selected       bool   `json:"selected"`
	StartTick      uint32 `json:"startTick"`
	EndTick        uint32 `json:"endTick"`
	Dispellable    bool   `json:"dispellable"`
	SourceDeath    string `json:"sourceDeath"`
	Priority       uint8  `json:"priority"`
	GroupID        string `json:"groupId"`
	FactorBPS      int64  `json:"factorBps"`
	Points         int64  `json:"points"`
	Period         uint32 `json:"period"`
	Channel        string `json:"channel"`
	CoefficientBPS int64  `json:"coefficientBps"`
}
type Dispel struct {
	Origin     Origin `json:"origin"`
	Transition string `json:"transition"`
	Removes    string `json:"removes"`
	AppliesAt  uint32 `json:"appliesAt"`
}
type Reaction struct {
	ReactionID     string   `json:"reactionId"`
	RootID         string   `json:"rootId"`
	ParentOriginID string   `json:"parentOriginId"`
	BindingID      string   `json:"bindingId"`
	OwnerID        string   `json:"ownerId"`
	LockedEnemyID  string   `json:"lockedEnemyId"`
	Depth          uint8    `json:"depth"`
	Due            uint32   `json:"due"`
	ActualLoss     int64    `json:"actualLoss"`
	Transition     string   `json:"transition"`
	Targets        []string `json:"targets"`
	Reason         string   `json:"reason"`
}
type EnergyEffect struct {
	Origin Origin `json:"origin"`
	Points int64  `json:"points"`
}
type IntrinsicEnergy struct {
	Kind        string `json:"kind"`
	Points      int64  `json:"points"`
	SkillID     string `json:"skillId"`
	Ordinal     uint32 `json:"ordinal"`
	OriginID    string `json:"originId"`
	ReleaseTick uint32 `json:"releaseTick"`
}
type EnergySettlement struct {
	ActorID   string            `json:"actorId"`
	Stage     string            `json:"stage"`
	Before    int64             `json:"before"`
	After     int64             `json:"after"`
	Effects   []EnergyEffect    `json:"effects"`
	Intrinsic []IntrinsicEnergy `json:"intrinsic"`
}
type Move struct {
	ActorID string   `json:"actorId"`
	From    Position `json:"from"`
	To      Position `json:"to"`
}
type Cast struct {
	ActorID       string   `json:"actorId"`
	SkillID       string   `json:"skillId"`
	Ordinal       uint32   `json:"ordinal"`
	CastID        string   `json:"castId"`
	RootID        string   `json:"rootId"`
	Targets       []string `json:"targets"`
	LostTargets   []string `json:"lostTargets"`
	Transition    string   `json:"transition"`
	Reason        string   `json:"reason"`
	WindupTicks   uint32   `json:"windupTicks"`
	RecoveryTicks uint32   `json:"recoveryTicks"`
	ReleaseTick   uint32   `json:"releaseTick"`
}
