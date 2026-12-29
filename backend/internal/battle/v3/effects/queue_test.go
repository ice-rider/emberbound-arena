package effects

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

type reactionHitFixture struct {
	ID     string
	Amount int64
	Rank   []json.RawMessage
}
type reactionFixtureBatch struct {
	Tick                 uint32
	StartHP, MaxHP, Heal int64
	Guards               []struct {
		EffectID             string
		SourceSlot, Priority uint8
		Start, End, Ordinal  uint32
		Points               int64
	}
	Hits                             []reactionHitFixture
	ExpectedHP                       int64
	ExpectedLosses, ExpectedAbsorbed map[string]int64
}
type reactionFixture struct {
	Batches      map[string]reactionFixtureBatch
	Competitions []struct {
		Name, Batch      string
		When             Trigger
		AlreadyConsumed  bool
		Winner           string
		Admitted         int
		ExecutionTargets *int
	}
	Budgets []struct {
		Name                               string
		TickBefore, BattleBefore, Admitted int
		Allowed                            bool
	}
}

func decode[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func reactionBatch(t *testing.T, v reactionFixtureBatch) (map[string]Actor, damage.Result, map[damage.ActionKey]string) {
	t.Helper()
	a := actor("source", "source", Kiln, damage.Attacker, 2, 1000, 10000)
	d := actor("target", "target", Fold, damage.Defender, 3, v.MaxHP, 10000)
	d.HP = v.StartHP
	g := actor("guard", "guardian", Fold, damage.Defender, 1, 1000, 10000)
	actors := map[string]Actor{a.ID: a, d.ID: d, g.ID: g}
	in := damage.SnapshotInput{Tick: v.Tick, Fighters: []damage.Fighter{a.Fighter, d.Fighter, g.Fighter}}
	for _, guard := range v.Guards {
		e := Definition{ID: guard.EffectID}
		root := damage.ActionKey{Root: damage.RootAction{Owner: g.Slot, Kind: damage.Cast, Tick: guard.Start, SkillID: e.ID, Ordinal: guard.Ordinal}}
		p, err := emit(root, g, d, e.ID, e, damage.ActionToken{Kind: damage.Direct}, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		in.Shields = append(in.Shields, damage.Shield{Key: p.origin.Key, SourceID: g.ID, TargetID: d.ID, SkillID: e.ID, EffectID: e.ID,
			Mode: damage.StrongestSingleHit, Points: guard.Points, Priority: guard.Priority, StartTick: guard.Start, EndTick: guard.End})
	}
	var hits []damage.DamageIntent
	ids := make(map[damage.ActionKey]string)
	immune := false
	for _, h := range v.Hits {
		r := h.Rank
		k := damage.ActionKey{Root: damage.RootAction{Owner: damage.Slot{Side: damage.Attacker, Number: decode[uint8](t, r[4])},
			Kind: decode[damage.RootKind](t, r[5]), Tick: decode[uint32](t, r[6]), SkillID: decode[string](t, r[7]), Ordinal: decode[uint32](t, r[8])}}
		path := decode[[][]json.RawMessage](t, r[9])
		k.PathLen = uint8(len(path))
		for i, p := range path {
			k.Path[i] = damage.ActionStep{Token: damage.ActionToken{Kind: decode[damage.TokenKind](t, p[0]), BindingID: decode[string](t, p[1])},
				EffectID: decode[string](t, p[2]), EmitterRole: decode[damage.Relation](t, p[3]), EmitterSlot: decode[uint8](t, p[4]), TargetRole: decode[damage.Relation](t, p[5]), TargetSlot: decode[uint8](t, p[6]), PeriodOrdinal: decode[uint32](t, p[7])}
		}
		ids[k] = h.ID
		hits = append(hits, damage.DamageIntent{Origin: damage.Origin{Key: k, SourceID: a.ID, TargetID: d.ID, SkillID: decode[string](t, r[1]), EffectID: decode[string](t, r[2])},
			Channel: damage.Physical, CoefficientBPS: max(int64(1), h.Amount)})
		immune = immune || h.Amount == 0
	}
	if immune {
		in.Groups = []damage.Group{{ID: "immune", Stage: damage.Incoming, Policy: damage.Replace, MaxStacks: 1}}
		p, err := emit(damage.ActionKey{Root: damage.RootAction{Owner: d.Slot, Kind: damage.Cast, SkillID: "immune", Tick: 1}}, d, d, "immune", Definition{ID: "immune"}, damage.ActionToken{Kind: damage.Direct}, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		in.Modifiers = []damage.Modifier{{Key: p.origin.Key, SourceID: d.ID, TargetID: d.ID, SkillID: "immune", EffectID: "immune", GroupID: "immune", StartTick: 1, EndTick: 10, FactorBPS: 0}}
	}
	var heals []damage.HealIntent
	if v.Heal > 0 {
		p, err := emit(damage.ActionKey{Root: damage.RootAction{Owner: d.Slot, Kind: damage.Cast, SkillID: "heal", Tick: v.Tick}}, d, d, "heal", Definition{ID: "heal"}, damage.ActionToken{Kind: damage.Direct}, "", 0)
		if err != nil {
			t.Fatal(err)
		}
		heals = []damage.HealIntent{{Origin: p.origin, CoefficientBPS: v.Heal}}
	}
	s, err := damage.NewSnapshot(in)
	if err != nil {
		t.Fatal(err)
	}
	result, err := damage.ResolveBatch(s, hits, heals)
	if err != nil {
		t.Fatal(err)
	}
	d.HP = result.Targets[0].AfterHP
	actors[d.ID] = d
	losses, absorbed := map[string]int64{}, map[string]int64{}
	for _, h := range result.Hits {
		if h.ActualLoss > 0 {
			losses[ids[h.Key]] = h.ActualLoss
		}
		if h.Absorbed > 0 {
			absorbed[ids[h.Key]] = h.Absorbed
		}
	}
	if d.HP != v.ExpectedHP || !reflect.DeepEqual(losses, v.ExpectedLosses) || !reflect.DeepEqual(absorbed, v.ExpectedAbsorbed) {
		t.Fatal("reaction input solver differs from accepted numeric witness")
	}
	return actors, result, ids
}

func TestAcceptedReactionAndBudgetFixtures(t *testing.T) {
	f := fixture[reactionFixture](t, "reaction-vectors.json")
	if len(f.Competitions) != 6 || len(f.Budgets) != 5 {
		t.Fatal("unexpected accepted fixture count")
	}
	for _, v := range f.Competitions {
		t.Run(v.Name, func(t *testing.T) {
			batch := f.Batches[v.Batch]
			actors, b, ids := reactionBatch(t, batch)
			origin := Definition{ID: "double-strike", Op: Damage, Selector: Selector{Which: LockedEnemy}, Channel: damage.Physical, CoefficientBPS: 10000}
			response := Definition{ID: "response", Op: Shield, Selector: Selector{Which: Self}, Points: 10, Ticks: 2, Mode: damage.StrongestSingleHit, SourceDeath: Persist}
			if v.ExecutionTargets != nil {
				response = Definition{ID: "response", Op: Damage, Selector: Selector{Which: LockedEnemy, School: Vault}, Channel: damage.Physical, CoefficientBPS: 10000}
			}
			c := compiled(t, nil, []Definition{origin, response}, []Binding{{ID: "strike", Owner: "source", When: Signature, Effect: origin.ID},
				{ID: "react", Owner: "target", When: v.When, ListenTo: origin.ID, Effect: response.ID}}, map[string]School{"source": Kiln, "target": Fold, "guardian": Fold})
			var consumed *consumption
			before := 0
			if v.AlreadyConsumed {
				consumed = consumed.with(map[reactionKey]Reaction{{root: b.Hits[0].Key.Root, owner: "target", binding: "react"}: {}})
				before = 1
			}
			plan, err := c.qualify(batch.Tick, actors, b, consumed, before)
			if err != nil {
				t.Fatal(err)
			}
			winner := ""
			if len(plan.items) > 0 {
				winner = ids[plan.items[0].ParentKey]
			}
			if len(plan.items) != v.Admitted || winner != v.Winner || plan.total != before+v.Admitted || consumed.count() != before {
				t.Fatalf("admission winner/count %s/%d expected %s/%d", winner, len(plan.items), v.Winner, v.Admitted)
			}
			if v.ExecutionTargets != nil {
				s := &State{catalog: c, tick: batch.Tick + 1, actors: actors, queue: plan.items, total: plan.total, consumed: plan.consumed}
				f := begin(t, s)
				if len(f.executed) != 1 || len(f.executed[0].Targets) != *v.ExecutionTargets || f.executed[0].Cancelled != "no-target" {
					t.Fatal("expected empty execution")
				}
				next, _, err := f.Resolve(Declarations{})
				if err != nil || next.total != plan.total {
					t.Fatal("admitted cancellation refunded budget")
				}
			}
		})
	}
	for _, v := range f.Budgets {
		t.Run(v.Name, func(t *testing.T) {
			err := checkAdmissionBudget(v.TickBefore, v.BattleBefore, v.Admitted)
			if (err == nil) != v.Allowed || err != nil && !errors.Is(err, ErrEffectBudgetExceeded) {
				t.Fatalf("budget fixture mismatch: %v", err)
			}
		})
	}
}
func TestThresholdReactionAndKnockoutNoRetarget(t *testing.T) {
	r := map[string]School{"attacker": Kiln, "victim": Fold}
	e := Definition{ID: "counter", Op: Damage, Selector: Selector{Which: LockedEnemy}, Channel: damage.Physical, CoefficientBPS: 10000}
	ko := e
	ko.ID = "finish"
	c := compiled(t, nil, []Definition{e, ko}, []Binding{
		{ID: "cross", Owner: "victim", When: HPCrossDown, ThresholdBPS: 5000, ListenTo: "basic", Effect: "counter"},
		{ID: "on-ko", Owner: "attacker", When: Knockout, ListenTo: "basic", Effect: "finish"}}, r)
	s := battle(t, c, cActor(c, "a", "attacker", damage.Attacker, 1, 1000, 60),
		cActor(c, "d", "victim", damage.Defender, 1, 100, 20), cActor(c, "d2", "victim", damage.Defender, 2, 30, 20))
	s, r0 := step(t, s, Declarations{Direct: []DirectAction{basic("a", "d", 1), basic("a", "d2", 2)}})
	if len(r0.Admitted) != 2 || s.actors["a"].HP != 1000 {
		t.Fatal("wrong threshold/KO qualification or same-tick recursion")
	}
	next, r1 := step(t, s, Declarations{})
	if len(r1.Executed) != 2 || len(r1.Damage.Hits) != 1 || next.actors["a"].HP != 980 {
		t.Fatal("reaction damage missed next-tick or KO retargeted")
	}
	h := r1.Damage.Hits[0]
	if h.Depth != 1 || h.EffectID != "counter" || h.ParentEventID != EventID(r0.Damage.Hits[0].Key) || h.Key.PathLen != 2 {
		t.Fatal("reaction lineage wrong")
	}
	if next.total != 2 {
		t.Fatal("empty KO reaction not consumed")
	}
}

func TestReactiveDotFreezesAfterDispelBeforeNewActivations(t *testing.T) {
	r := map[string]School{"attacker": Kiln, "victim": Fold}
	old := Definition{ID: "old", Op: Modify, Selector: Selector{Which: Self}, Group: "old-group", FactorBPS: 20000, Ticks: 20, SourceDeath: Persist, Dispellable: true}
	newMod := old
	newMod.ID = "new"
	newMod.Group = "new-group"
	purge := Definition{ID: "purge", Op: Dispel, Selector: Selector{Which: Self}, Removes: Modify}
	pulse := Definition{ID: "pulse", Op: Dot, Selector: Selector{Which: LockedEnemy}, Channel: damage.Physical, CoefficientBPS: 10000, Ticks: 3, Period: 1, SourceDeath: Persist}
	c := compiled(t, []damage.Group{{ID: "old-group", Stage: damage.Outgoing, Policy: damage.Replace, MaxStacks: 1},
		{ID: "new-group", Stage: damage.Outgoing, Policy: damage.Replace, MaxStacks: 1}}, []Definition{old, newMod, purge, pulse}, []Binding{
		{ID: "old-at-start", Owner: "victim", When: BattleStart, Effect: old.ID}, {ID: "new-cast", Owner: "victim", When: Signature, Effect: newMod.ID},
		{ID: "purge-cast", Owner: "victim", When: Signature, Effect: purge.ID}, {ID: "react-dot", Owner: "victim", When: HPLoss, ListenTo: "basic", Effect: pulse.ID}}, r)
	s := battle(t, c, cActor(c, "a", "attacker", damage.Attacker, 1, 1000, 10), cActor(c, "d", "victim", damage.Defender, 1, 1000, 100))
	s, r0 := step(t, s, Declarations{Direct: []DirectAction{basic("a", "d", 1)}, Releases: []SkillRelease{{ActorID: "d", SkillID: "release", When: Signature, Ordinal: 1}}})
	if len(r0.Admitted) != 1 {
		t.Fatal("missing dot admission")
	}
	s, r1 := step(t, s, Declarations{})
	if len(r1.Damage.Hits) != 0 || !statusPresent(s.active, "a", "pulse") || !statusPresent(s.active, "d", "new") || statusPresent(s.active, "d", "old") {
		t.Fatal("wrong boundary state")
	}
	_, r2 := step(t, s, Declarations{})
	h := hitTo(t, r2, "a")
	if h.Unshielded != 100 || h.Outgoing.Len() != 0 || h.Depth != 1 || h.FrozenApplication == nil {
		t.Fatal("reactive DoT froze pre-dispel or new activation")
	}
}

func TestDueReactionUsesFullRootBeforeImmediateSkill(t *testing.T) {
	r := map[string]School{"source": Kiln, "owner": Fold}
	d := Definition{ID: "retort", Op: Damage, Selector: Selector{Which: LockedEnemy}, Channel: damage.Physical, CoefficientBPS: 10000}
	c := compiled(t, nil, []Definition{d}, []Binding{{ID: "react", Owner: "owner", When: DamageResolved, ListenTo: "basic", Effect: d.ID}}, r)
	a, o := actor("a", "source", Kiln, damage.Attacker, 1, 100, 100), actor("o", "owner", Fold, damage.Defender, 1, 100, 100)
	makeReaction := func(rootSkill, immediate string) Reaction {
		key := damage.ActionKey{Root: damage.RootAction{Owner: a.Slot, Kind: damage.Cast, Tick: 1, SkillID: rootSkill, Ordinal: 1}, PathLen: 1, Path: [damage.MaxPath]damage.ActionStep{{Token: damage.ActionToken{Kind: damage.Binding, BindingID: immediate}, EffectID: "retort", EmitterRole: damage.Ally, EmitterSlot: 1, TargetRole: damage.Enemy, TargetSlot: 1}}}
		return Reaction{BindingID: "react", OwnerID: o.ID, Due: 2, ParentKey: key, ParentRank: damage.ImpactRank{SourceSlot: 1, SkillID: immediate, EffectID: "retort", RootRole: damage.Enemy, Key: key}}
	}
	alpha, zeta := makeReaction("a-open", "z-retort"), makeReaction("b-open", "a-retort")
	for _, mirror := range []bool{false, true} {
		if mirror {
			a.Slot.Side ^= 1
			o.Slot.Side ^= 1
			alpha.ParentKey.Root.Owner.Side ^= 1
			zeta.ParentKey.Root.Owner.Side ^= 1
			alpha.ParentRank.Key = alpha.ParentKey
			zeta.ParentRank.Key = zeta.ParentKey
		}
		items := []Reaction{zeta, alpha}
		c.orderReactions(items, map[string]Actor{a.ID: a, o.ID: o})
		if items[0].ParentKey.Root.SkillID != "a-open" {
			t.Fatal("due order used immediate skill instead of full root/path")
		}
	}
}
