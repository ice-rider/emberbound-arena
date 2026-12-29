package effects

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

var ErrEffectBudgetExceeded = errors.New("effect_budget_exceeded")

// Reaction is a single admitted binding invocation, not a count of its
// selected targets. ParentKey/Rank are from the qualifying impact.
type Reaction struct {
	BindingID, OwnerID, LockedEnemyID string
	ParentKey                         damage.ActionKey
	ParentEventID                     string
	ParentRank                        damage.ImpactRank
	Depth                             uint8
	Due                               uint32
	ActualLoss                        int64
}
type reactionKey struct {
	root           damage.RootAction
	owner, binding string
}

func (r Reaction) key() reactionKey { return reactionKey{r.ParentKey.Root, r.OwnerID, r.BindingID} }

// Copy-on-write sharding avoids copying the whole consumed history on each
// tick. Hashing chooses a shard only; complete semantic keys remain the
// equality test. Shards are never mutated after publishing a state.
const ledgerShards = 64

type consumption struct {
	shards [ledgerShards]map[reactionKey]bool
	size   int
}

func shardFor(k reactionKey) uint64 {
	h := uint64(14695981039346656037)
	add := func(s string) {
		for i := 0; i < len(s); i++ {
			h ^= uint64(s[i])
			h *= 1099511628211
		}
		h ^= 255
		h *= 1099511628211
	}
	add(k.root.SkillID)
	add(string(k.root.Kind))
	add(k.owner)
	add(k.binding)
	h ^= uint64(k.root.Ordinal)<<32 | uint64(k.root.Tick)
	h *= 1099511628211
	h ^= uint64(k.root.Owner.Side)<<8 | uint64(k.root.Owner.Number)
	h *= 1099511628211
	return h % ledgerShards
}
func (c *consumption) contains(k reactionKey) bool {
	return c != nil && c.shards[shardFor(k)][k]
}
func (c *consumption) count() int {
	if c == nil {
		return 0
	}
	return c.size
}
func (c *consumption) with(chosen map[reactionKey]Reaction) *consumption {
	next := new(consumption)
	if c != nil {
		*next = *c
	}
	var copied [ledgerShards]bool
	for key := range chosen {
		shard := shardFor(key)
		if !copied[shard] {
			next.shards[shard] = maps.Clone(next.shards[shard])
			if next.shards[shard] == nil {
				next.shards[shard] = make(map[reactionKey]bool)
			}
			copied[shard] = true
		}
		next.shards[shard][key] = true
		next.size++
	}
	return next
}

type reactionPlan struct {
	items    []Reaction
	consumed *consumption
	total    int
}

// chooseReaction does not mutate the current battle root-consumption set.
// Zero actual loss is valid for a qualifying positive unshielded hit.
func chooseReaction(chosen map[reactionKey]Reaction, consumed *consumption, r Reaction) {
	key := r.key()
	if consumed.contains(key) {
		return
	}
	old, ok := chosen[key]
	if !ok || r.ActualLoss > old.ActualLoss || r.ActualLoss == old.ActualLoss && r.ParentRank.Compare(old.ParentRank) < 0 {
		chosen[key] = r
	}
}
func (c *Catalog) bindingFor(owner Actor, id string) (Binding, bool) {
	for _, b := range c.owners[owner.HeroID] {
		if b.ID == id {
			return b, true
		}
	}
	return Binding{}, false
}

func (c *Catalog) orderReactions(items []Reaction, actors map[string]Actor) {
	slices.SortFunc(items, func(a, b Reaction) int {
		x, y := actors[a.OwnerID], actors[b.OwnerID]
		ab, _ := c.bindingFor(x, a.BindingID)
		bb, _ := c.bindingFor(y, b.BindingID)
		// Last absolute side compares presentation only, not admission.
		return cmp.Or(cmp.Compare(a.Due, b.Due), cmp.Compare(c.effects[bb.Effect].Priority, c.effects[ab.Effect].Priority),
			cmp.Compare(a.BindingID, b.BindingID), cmp.Compare(x.Slot.Number, y.Slot.Number),
			cmp.Compare(relation(a.ParentKey.Root.Owner.Side, x.Slot.Side), relation(b.ParentKey.Root.Owner.Side, y.Slot.Side)),
			a.ParentRank.Compare(b.ParentRank), cmp.Compare(x.Slot.Side, y.Slot.Side))
	})
}

func checkAdmissionBudget(tickBefore, battleBefore, added int) error {
	if tickBefore < 0 || tickBefore > MaxReactionsPerTick || battleBefore < 0 || battleBefore > MaxReactionsPerBattle || added < 0 || added > MaxReactionsPerTick-tickBefore || added > MaxReactionsPerBattle-battleBefore {
		return ErrEffectBudgetExceeded
	}
	return nil
}

// admit atomically charges all newly chosen triples after qualification and
// tie arbitration, including those whose future selector may find no target.
func (c *Catalog) admit(chosen map[reactionKey]Reaction, consumed *consumption, battleBefore int, actors map[string]Actor) (reactionPlan, error) {
	if err := checkAdmissionBudget(0, battleBefore, len(chosen)); err != nil {
		return reactionPlan{}, err
	}
	if len(chosen) == 0 {
		return reactionPlan{consumed: consumed, total: battleBefore}, nil
	}
	items := make([]Reaction, 0, len(chosen))
	for key, r := range chosen {
		if consumed.contains(key) || r.Depth > damage.MaxDepth || r.ParentKey.PathLen >= damage.MaxPath {
			return reactionPlan{}, fmt.Errorf("invalid or duplicate reaction provenance")
		}
		items = append(items, r)
	}
	next := consumed.with(chosen)
	c.orderReactions(items, actors)
	return reactionPlan{items: items, consumed: next, total: battleBefore + len(items)}, nil
}
func (c *Catalog) qualify(tick uint32, after map[string]Actor, batch damage.Result, consumed *consumption, beforeTotal int) (reactionPlan, error) {
	deltas := make(map[string]damage.TargetDelta, len(batch.Targets))
	for _, d := range batch.Targets {
		deltas[d.TargetID] = d
	}
	chosen := make(map[reactionKey]Reaction)
	for _, hit := range batch.Hits {
		target, source := after[hit.TargetID], after[hit.SourceID]
		delta := deltas[target.ID]
		primary := delta.PrimaryLoss != nil && *delta.PrimaryLoss == hit.Key && hit.ActualLoss > 0
		for _, owner := range []Actor{target, source} {
			if owner.HP == 0 {
				continue
			} // simultaneous defeat cannot initiate a new reaction
			for _, binding := range c.owners[owner.HeroID] {
				if !reactive(binding.When) || binding.ListenTo != hit.EffectID {
					continue
				}
				match := false
				if owner.ID == target.ID {
					switch binding.When {
					case DamageResolved:
						match = hit.Unshielded > 0
					case HPLoss:
						match = hit.ActualLoss > 0
					case HPCrossDown:
						threshold := binding.ThresholdBPS * target.MaxHP
						match = primary && delta.BeforeHP*damage.Basis > threshold && delta.AfterHP*damage.Basis <= threshold
					}
				} else if owner.ID == source.ID && binding.When == Knockout {
					match = primary && delta.Knockout
				}
				if !match {
					continue
				}
				locked := source.ID
				if owner.ID == source.ID {
					locked = target.ID
				}
				r := Reaction{BindingID: binding.ID, OwnerID: owner.ID, LockedEnemyID: locked,
					ParentKey: hit.Key, ParentEventID: EventID(hit.Key), ParentRank: hit.ImpactRank(), Depth: hit.Depth + 1, Due: tick + 1, ActualLoss: hit.ActualLoss}
				chooseReaction(chosen, consumed, r)
			}
		}
	}
	return c.admit(chosen, consumed, beforeTotal, after)
}
