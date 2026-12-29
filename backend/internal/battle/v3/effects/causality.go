package effects

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

// EventID is the stable internal reference for one emission. It derives from
// the complete typed key; wire event IDs and sequences are defined in #141.
func EventID(k damage.ActionKey) string {
	raw, _ := json.Marshal(k) // this closed value type cannot fail serialization
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

type emission struct {
	origin damage.Origin
	def    Definition
}

func emit(key damage.ActionKey, owner, target Actor, skill string, e Definition, token damage.ActionToken, parent string, depth uint8) (emission, error) {
	if key.PathLen >= damage.MaxPath || depth > damage.MaxDepth {
		return emission{}, fmt.Errorf("reaction depth exceeded")
	}
	key.Path[key.PathLen] = damage.ActionStep{Token: token, EffectID: e.ID,
		EmitterRole: relation(key.Root.Owner.Side, owner.Slot.Side), EmitterSlot: owner.Slot.Number,
		TargetRole: relation(key.Root.Owner.Side, target.Slot.Side), TargetSlot: target.Slot.Number}
	key.PathLen++
	return emission{origin: damage.Origin{Key: key, SourceID: owner.ID, TargetID: target.ID, SkillID: skill, EffectID: e.ID, ParentEventID: parent, Depth: depth}, def: e}, nil
}

func effectRank(o damage.Origin, actors map[string]Actor) damage.ImpactRank {
	source, target := actors[o.SourceID], actors[o.TargetID]
	return damage.ImpactRank{SourceSlot: source.Slot.Number, SkillID: o.SkillID, EffectID: o.EffectID,
		RootRole: relation(o.Key.Root.Owner.Side, target.Slot.Side), Key: o.Key}
}

// Due-queue presentation compares the *complete causal key*, relative to
// the reaction owner, after priority/binding/relative slot. Unlike choosing
// the parent impact, it must not compare the immediate skill/effect before
// the root. Reuse the canonical root/path comparator with its impact-only
// prefix deliberately zeroed.
func compareCausalAction(a, b damage.ActionKey, aSide, bSide damage.Side) int {
	ar := damage.ImpactRank{RootRole: relation(a.Root.Owner.Side, aSide), Key: a}
	br := damage.ImpactRank{RootRole: relation(b.Root.Owner.Side, bSide), Key: b}
	return ar.Compare(br)
}
