package effects

import (
	"fmt"
	"maps"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

const EnergyCap int64 = 100

type EnergyStage string

const (
	BoundaryEnergy    EnergyStage = "boundary"
	DeclarationEnergy EnergyStage = "declaration"
	SettlementEnergy  EnergyStage = "settlement"
)

type IntrinsicKind string

const (
	Regen         IntrinsicKind = "regen"
	SignatureCost IntrinsicKind = "signature-cost"
	BasicGain     IntrinsicKind = "basic-hit"
	LossGain      IntrinsicKind = "net-hp-loss"
)

// IntrinsicContribution is not an authored effect or hostile drain.
// A signature cost identifies its accepted declaration (the release may
// later be cancelled); a landed basic or net loss points to an actual hit.
type IntrinsicContribution struct {
	Kind                 IntrinsicKind
	Points               int64
	SkillID              string
	Ordinal, ReleaseTick uint32
	Key                  *damage.ActionKey
}
type SignatureStart struct {
	ActorID, SkillID     string
	Ordinal, ReleaseTick uint32
}

func boundaryEnergy(t uint32, actors map[string]Actor) (map[string]Actor, []EnergyDelta) {
	if t == 0 || t%20 != 0 {
		return actors, nil
	}
	next := maps.Clone(actors)
	var out []EnergyDelta
	for _, a := range orderedActors(actors) {
		if a.HP == 0 || a.Energy == EnergyCap {
			continue
		}
		before := a.Energy
		a.Energy = min(EnergyCap, before+7)
		next[a.ID] = a
		out = append(out, EnergyDelta{Stage: BoundaryEnergy, ActorID: a.ID, Before: before, After: a.Energy,
			Intrinsic: []IntrinsicContribution{{Kind: Regen, Points: 7}}})
	}
	return next, out
}

// Costs belong only to server-accepted cast starts, never to a later
// release. All actors see the same post-regeneration declaration snapshot.
func (f *Frame) paySignatures(actors map[string]Actor, starts []SignatureStart) ([]EnergyDelta, error) {
	seen := make(map[string]bool, len(starts))
	var out []EnergyDelta
	for _, start := range starts {
		a, ok := f.actors[start.ActorID]
		if !ok || a.HP == 0 || a.Energy != EnergyCap || f.SignatureBlocked(a.ID) || !validID(start.SkillID) || start.SkillID == "basic" ||
			start.Ordinal == 0 || start.ReleaseTick <= f.tick || start.ReleaseTick-f.tick > 120 || seen[a.ID] {
			return nil, fmt.Errorf("invalid or duplicate signature start")
		}
		seen[a.ID] = true
		after := actors[a.ID]
		after.Energy = 0
		actors[a.ID] = after
		out = append(out, EnergyDelta{Stage: DeclarationEnergy, ActorID: a.ID, Before: a.Energy, After: 0,
			Intrinsic: []IntrinsicContribution{{Kind: SignatureCost, Points: -EnergyCap, SkillID: start.SkillID, Ordinal: start.Ordinal, ReleaseTick: start.ReleaseTick}}})
	}
	slices.SortFunc(out, func(a, b EnergyDelta) int { return actorOrder(actors[a.ActorID], actors[b.ActorID]) })
	return out, nil
}

func resolutionIntrinsic(batch damage.Result) map[string][]IntrinsicContribution {
	out := make(map[string][]IntrinsicContribution)
	for _, h := range batch.Hits {
		if h.SkillID == "basic" && h.EffectID == "basic" {
			key := h.Key
			out[h.SourceID] = append(out[h.SourceID], IntrinsicContribution{Kind: BasicGain, Points: 10, SkillID: "basic", Key: &key})
		}
	}
	for _, d := range batch.Targets {
		if d.AfterHP > 0 && d.AfterHP < d.BeforeHP {
			var key *damage.ActionKey
			if d.PrimaryLoss != nil {
				k := *d.PrimaryLoss
				key = &k
			}
			out[d.TargetID] = append(out[d.TargetID], IntrinsicContribution{Kind: LossGain, Points: 4, Key: key})
		}
	}
	return out
}
