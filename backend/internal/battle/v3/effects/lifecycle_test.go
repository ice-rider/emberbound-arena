package effects

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

func actor(id, hero string, school School, side damage.Side, slot uint8, hp, attack int64) Actor {
	return Actor{Fighter: damage.Fighter{ID: id, Slot: damage.Slot{Side: side, Number: slot}, HP: hp, MaxHP: hp, Attack: attack}, HeroID: hero, School: school}
}
func cActor(c *Catalog, id, hero string, side damage.Side, slot uint8, hp, attack int64) Actor {
	return actor(id, hero, c.roster[hero], side, slot, hp, attack)
}
func basic(source, target string, ordinal uint32) DirectAction {
	return DirectAction{SourceID: source, TargetID: target, SkillID: "basic", Ordinal: ordinal, Effect: Definition{ID: "basic", Op: Damage, Channel: damage.Physical, CoefficientBPS: 10000}}
}
func battle(t *testing.T, c *Catalog, actors ...Actor) *State {
	t.Helper()
	s, err := NewState(c, actors)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func begin(t *testing.T, s *State) *Frame {
	t.Helper()
	f, err := s.BeginTick()
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func step(t *testing.T, s *State, in Declarations) (*State, TickResult) {
	t.Helper()
	next, out, err := begin(t, s).Resolve(in)
	if err != nil {
		t.Fatal(err)
	}
	return next, out
}
func compiled(t *testing.T, groups []damage.Group, defs []Definition, bindings []Binding, roster map[string]School) *Catalog {
	t.Helper()
	c, err := compile(groups, defs, bindings, roster)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func statusPresent(ss []Status, target, effect string) bool {
	for _, s := range ss {
		if s.Origin.TargetID == target && s.Definition.ID == effect {
			return true
		}
	}
	return false
}
func hasEvent(events []StatusEvent, target, effect, reason string) bool {
	for _, e := range events {
		if e.Status.Origin.TargetID == target && e.Status.Definition.ID == effect && e.Reason == reason {
			return true
		}
	}
	return false
}
func hitTo(t *testing.T, r TickResult, target string) damage.DamageResolved {
	t.Helper()
	for _, h := range r.Damage.Hits {
		if h.TargetID == target {
			return h
		}
	}
	t.Fatalf("no hit on %s", target)
	return damage.DamageResolved{}
}
func TestAuraProtectsSimultaneousRecipientsAndDiesNextBoundary(t *testing.T) {
	c := loadExample(t)
	s := battle(t, c, cActor(c, "orra", "orra", damage.Defender, 1, 40, 100), cActor(c, "iven", "iven", damage.Defender, 2, 1000, 100),
		cActor(c, "ally", "drost", damage.Defender, 3, 1000, 100), cActor(c, "enemy", "vorren", damage.Attacker, 1, 1000, 100), cActor(c, "enemy-two", "veskar", damage.Attacker, 2, 1000, 100))
	s, r := step(t, s, Declarations{Direct: []DirectAction{basic("enemy", "orra", 1), basic("enemy", "iven", 2), basic("enemy", "ally", 3)}})
	if h := hitTo(t, r, "iven"); h.Unshielded != 25 || h.Absorbed != 10 || h.ActualLoss != 15 {
		t.Fatalf("personal aura + shield got %d/%d/%d", h.Unshielded, h.Absorbed, h.ActualLoss)
	}
	if h := hitTo(t, r, "ally"); h.Unshielded != 50 {
		t.Fatal("team aura did not protect other ally in KO tick")
	}
	if s.actors["orra"].HP != 0 || len(r.Admitted) != 1 {
		t.Fatal("KO or reaction admission wrong")
	}
	f := begin(t, s)
	if statusPresent(f.ActiveStatuses(), "ally", "team-ward") || !statusPresent(f.ActiveStatuses(), "iven", "focus-ward") || !statusPresent(f.ActiveStatuses(), "iven", "response-ward") {
		t.Fatal("cleanup or next-tick reaction status wrong")
	}
	s, r, err := f.Resolve(Declarations{Direct: []DirectAction{basic("enemy", "iven", 4), basic("enemy", "ally", 5)}})
	if err != nil {
		t.Fatal(err)
	}
	if !hasEvent(r.StatusEvents, "ally", "team-ward", "source-ko") || hitTo(t, r, "ally").Unshielded != 100 || hitTo(t, r, "iven").HPIntent != 44 {
		t.Fatal("aura removal + personal duration/reactive shield wrong")
	}
	for s.NextTick() < 100 {
		s, _ = step(t, s, Declarations{})
	}
	at100 := begin(t, s)
	if statusPresent(at100.ActiveStatuses(), "iven", "focus-ward") {
		t.Fatal("status remained at end of [0,100)")
	}
	if !hasEvent(at100.events, "iven", "focus-ward", "expired") {
		t.Fatal("expiry event missing")
	}
}

func dotCatalog(t *testing.T) *Catalog {
	r := map[string]School{"caster": Kiln, "ally": Tide, "enemy": Fold}
	boost := Definition{ID: "boost", Op: Modify, Selector: Selector{Which: Self}, Group: "out", FactorBPS: 20000, Ticks: 1, SourceDeath: Remove, Dispellable: true}
	persist := Definition{ID: "pulse", Op: Dot, Selector: Selector{Which: LockedEnemy}, Channel: damage.Physical, CoefficientBPS: 10000, Ticks: 6, Period: 2, SourceDeath: Persist, Dispellable: true}
	remove := persist
	remove.ID = "pulse-remove"
	remove.SourceDeath = Remove
	purge := Definition{ID: "purge", Op: Dispel, Selector: Selector{Which: Self}, Removes: Dot}
	bs := []Binding{{ID: "boost-at-start", Owner: "caster", When: BattleStart, Effect: "boost"}, {ID: "pulse-on-cast", Owner: "caster", When: Signature, Effect: "pulse"},
		{ID: "pulse-remove-on-cast", Owner: "caster", When: Signature, Effect: "pulse-remove"}, {ID: "purge-cast", Owner: "enemy", When: Secondary, Effect: "purge"}}
	return compiled(t, []damage.Group{{ID: "out", Stage: damage.Outgoing, Policy: damage.Replace, MaxStacks: 1}}, []Definition{boost, persist, remove, purge}, bs, r)
}
func TestDotIntervalsFrozenSourceAndDispel(t *testing.T) {
	for _, dispel := range []bool{false, true} {
		t.Run(fmt.Sprintf("dispel-%v", dispel), func(t *testing.T) {
			c := dotCatalog(t)
			s := battle(t, c, cActor(c, "caster", "caster", damage.Attacker, 1, 40, 50), cActor(c, "ally", "ally", damage.Attacker, 2, 1000, 100), cActor(c, "enemy", "enemy", damage.Defender, 1, 1000, 100))
			s, _ = step(t, s, Declarations{Direct: []DirectAction{basic("enemy", "caster", 1)}, Releases: []SkillRelease{{ActorID: "caster", SkillID: "sig", When: Signature, LockedEnemyID: "enemy", Ordinal: 1}}})
			var due []uint32
			for s.NextTick() <= 8 {
				tick := s.NextTick()
				in := Declarations{}
				if dispel && tick == 3 {
					in.Releases = []SkillRelease{{ActorID: "enemy", SkillID: "purge-skill", When: Secondary, Ordinal: 2}}
				}
				var r TickResult
				s, r = step(t, s, in)
				if tick == 1 && !hasEvent(r.StatusEvents, "enemy", "pulse-remove", "source-ko") {
					t.Fatal("pending remove-DoT from KO source activated")
				}
				if tick == 4 && dispel && !hasEvent(r.StatusEvents, "enemy", "pulse", "dispelled") {
					t.Fatal("DoT not dispelled")
				}
				if tick == 7 && !dispel && !hasEvent(r.StatusEvents, "enemy", "pulse", "expired") {
					t.Fatal("expiry event missing")
				}
				for _, h := range r.Damage.Hits {
					due = append(due, tick)
					if h.EffectID != "pulse" || h.Unshielded != 100 || h.FrozenApplication == nil || h.ParentEventID != EventID(*h.FrozenApplication) {
						t.Fatal("frozen DoT/lineage wrong")
					}
				}
			}
			want := []uint32{3, 5}
			if dispel {
				want = []uint32{3}
			}
			if !reflect.DeepEqual(due, want) {
				t.Fatalf("periodic ticks %v want %v", due, want)
			}
		})
	}
}
func TestDispelOldNotNewControlAndEnergy(t *testing.T) {
	r := map[string]School{"caster": Kiln, "enemy": Fold}
	old := Definition{ID: "old", Op: Shield, Mode: damage.StrongestSingleHit, Selector: Selector{Which: Self}, Points: 10, Ticks: 20, SourceDeath: Persist, Dispellable: true}
	newSh := old
	newSh.ID = "new"
	newSh.Points = 6
	purge := Definition{ID: "purge", Op: Dispel, Selector: Selector{Which: Self}, Removes: Shield}
	control := Definition{ID: "silence", Op: Control, Selector: Selector{Which: LockedEnemy}, Blocks: "signature-start", Ticks: 2, SourceDeath: Remove, Dispellable: true}
	bs := []Binding{{ID: "old-start", Owner: "caster", When: BattleStart, Effect: "old"}, {ID: "new-cast", Owner: "caster", When: Signature, Effect: "new"},
		{ID: "purge-cast", Owner: "caster", When: Signature, Effect: "purge"}, {ID: "silence-cast", Owner: "enemy", When: Signature, Effect: "silence"}}
	c := compiled(t, nil, []Definition{old, newSh, purge, control}, bs, r)
	a, d := cActor(c, "a", "caster", damage.Attacker, 1, 100, 100), cActor(c, "d", "enemy", damage.Defender, 1, 100, 100)
	a.Energy = 50
	s := battle(t, c, a, d)
	s, _ = step(t, s, Declarations{Releases: []SkillRelease{{ActorID: "a", SkillID: "guard", When: Signature, Ordinal: 1}, {ActorID: "d", SkillID: "sil", When: Signature, LockedEnemyID: "a", Ordinal: 1}}})
	f := begin(t, s)
	if !f.SignatureBlocked("a") || statusPresent(f.ActiveStatuses(), "a", "old") || !statusPresent(f.ActiveStatuses(), "a", "new") || !hasEvent(f.events, "a", "old", "dispelled") {
		t.Fatal("boundary dispel/control/new status wrong")
	}
	// Already released skill is legal under control; simultaneous energy
	// gain and drain clamp once, not as sequential +/-100.
	next, out, err := f.Resolve(Declarations{Direct: []DirectAction{
		{SourceID: "a", TargetID: "a", SkillID: "charge", Ordinal: 2, Effect: Definition{ID: "charge", Op: Energy, Points: 100}},
		{SourceID: "d", TargetID: "a", SkillID: "drain", Ordinal: 2, Effect: Definition{ID: "drain", Op: Energy, Points: -100}},
		{SourceID: "a", TargetID: "d", SkillID: "already-casting", Ordinal: 3, Effect: Definition{ID: "legacy-cast", Op: Damage, Channel: damage.Physical, CoefficientBPS: 1000}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Energy[0].After != 50 || len(out.Energy[0].Contributions) != 2 || len(out.AppliedDispels) != 1 || out.AppliedDispels[0].Origin.EffectID != "purge" || hitTo(t, out, "d").HPIntent != 10 {
		t.Fatal("resolved skill/energy wrong")
	}
	next, _ = step(t, next, Declarations{})
	if begin(t, next).SignatureBlocked("a") {
		t.Fatal("control survives end")
	}
}
func TestAdmissionBudgetIsAtomicInActualTick(t *testing.T) {
	r := map[string]School{"attacker": Kiln, "victim": Fold}
	ward := Definition{ID: "ward", Op: Shield, Selector: Selector{Which: Self}, Mode: damage.StrongestSingleHit, Points: 10, Ticks: 2, SourceDeath: Persist}
	c := compiled(t, nil, []Definition{ward}, []Binding{{ID: "react", Owner: "victim", When: DamageResolved, ListenTo: "basic", Effect: "ward"}}, r)
	s := battle(t, c, cActor(c, "a", "attacker", damage.Attacker, 1, 1000, 1), cActor(c, "d", "victim", damage.Defender, 1, 1000000, 1))
	var actions []DirectAction
	for i := uint32(1); i <= 257; i++ {
		actions = append(actions, basic("a", "d", i))
	}
	f := begin(t, s)
	if next, out, err := f.Resolve(Declarations{Direct: actions}); !errors.Is(err, ErrEffectBudgetExceeded) || next != nil || !reflect.DeepEqual(out, TickResult{}) {
		t.Fatalf("overflow partial result %v", err)
	}
	if s.actors["d"].HP != 1000000 || s.total != 0 || s.consumed.count() != 0 {
		t.Fatal("failed tick mutated state")
	}
	next, out, err := f.Resolve(Declarations{Direct: actions[:256]})
	if err != nil || len(out.Admitted) != 256 || next.total != 256 || next.actors["d"].HP != 999744 {
		t.Fatalf("inclusive capacity failed: %v", err)
	}
	after, report := step(t, next, Declarations{})
	if len(report.Executed) != 256 || after.total != 256 {
		t.Fatal("admission counted again during execution")
	}
	if len(after.active) != 1 {
		t.Fatal("identical ward refreshes stacked")
	}
}
func TestMirroredAndPermutedVirtualTick(t *testing.T) {
	c := loadExample(t)
	actors := []Actor{cActor(c, "a1", "orra", damage.Attacker, 1, 1000, 100), cActor(c, "a2", "iven", damage.Attacker, 2, 1000, 100),
		cActor(c, "d1", "orra", damage.Defender, 1, 1000, 100), cActor(c, "d2", "iven", damage.Defender, 2, 1000, 100)}
	actions := []DirectAction{basic("a1", "d2", 1), basic("d1", "a2", 1), basic("a2", "d1", 1), basic("d2", "a1", 1)}
	s := battle(t, c, actors...)
	s1, r1 := step(t, s, Declarations{Direct: actions})
	slices.Reverse(actors)
	slices.Reverse(actions)
	s2, r2 := step(t, battle(t, c, actors...), Declarations{Direct: actions})
	if !reflect.DeepEqual(r1, r2) || !reflect.DeepEqual(s1.Actors(), s2.Actors()) {
		t.Fatal("permutation changed result")
	}
	for i := range actors {
		actors[i].Slot.Side ^= 1
	}
	m, rm := step(t, battle(t, c, actors...), Declarations{Direct: actions})
	for id, a := range s1.actors {
		if m.actors[id].HP != a.HP {
			t.Fatal("mirrored HP differs")
		}
	}
	for _, h := range r1.Damage.Hits {
		found := false
		for _, mh := range rm.Damage.Hits {
			if h.SourceID == mh.SourceID && h.TargetID == mh.TargetID {
				found = true
				if h.Absorbed != mh.Absorbed || h.ActualLoss != mh.ActualLoss {
					t.Fatal("side changed absorption/attribution")
				}
			}
		}
		if !found {
			t.Fatal("mirrored impact lost")
		}
	}
}

func TestModifierWaitsAndPromotesWithoutRefresh(t *testing.T) {
	r := map[string]School{"strong": Kiln, "weak": Tide, "enemy": Fold}
	g := damage.Group{ID: "ward", Stage: damage.Incoming, Policy: damage.Replace, MaxStacks: 1}
	strong := Definition{ID: "strong", Op: Modify, Selector: Selector{Which: AllAllies}, Group: g.ID, FactorBPS: 5000, Priority: 80, Ticks: 2, SourceDeath: Remove, Dispellable: true}
	weak := strong
	weak.ID = "weak"
	weak.FactorBPS = 8000
	weak.Priority = 20
	weak.Ticks = 4
	c := compiled(t, []damage.Group{g}, []Definition{strong, weak}, []Binding{{ID: "strong-start", Owner: "strong", When: BattleStart, Effect: strong.ID},
		{ID: "weak-start", Owner: "weak", When: BattleStart, Effect: weak.ID}}, r)
	s := battle(t, c, cActor(c, "strong", "strong", damage.Defender, 1, 1000, 100), cActor(c, "weak", "weak", damage.Defender, 2, 1000, 100), cActor(c, "enemy", "enemy", damage.Attacker, 1, 1000, 100))
	for tick, want := range []int64{50, 50, 80, 80, 100} {
		next, out := step(t, s, Declarations{Direct: []DirectAction{basic("enemy", "weak", uint32(tick))}})
		s = next
		h := hitTo(t, out, "weak")
		if h.Unshielded != want {
			t.Fatalf("tick%d got%d want%d", tick, h.Unshielded, want)
		}
		if tick == 2 && (h.Incoming.Len() != 1 || h.Incoming.At(0).StartTick != 0 || h.Incoming.At(0).EndTick != 4) {
			t.Fatal("waiting modifier refreshed on promotion")
		}
	}
}
func TestTerminalCancelsAdmittedReactionsAndPendingStatuses(t *testing.T) {
	r := map[string]School{"a": Kiln, "d": Fold}
	e := Definition{ID: "ko", Op: Damage, Selector: Selector{Which: LockedEnemy}, Channel: damage.Physical, CoefficientBPS: 10000}
	ward := Definition{ID: "ward", Op: Shield, Selector: Selector{Which: Self}, Mode: damage.StrongestSingleHit, Points: 10, Ticks: 10, SourceDeath: Persist}
	c := compiled(t, nil, []Definition{e, ward}, []Binding{{ID: "ko-event", Owner: "a", When: Knockout, ListenTo: "basic", Effect: e.ID},
		{ID: "ward-cast", Owner: "a", When: Signature, Effect: ward.ID}}, r)
	s := battle(t, c, cActor(c, "a", "a", damage.Attacker, 1, 1000, 100), cActor(c, "d", "d", damage.Defender, 1, 10, 100))
	next, out := step(t, s, Declarations{Releases: []SkillRelease{{ActorID: "a", SkillID: "ward-skill", When: Signature, Ordinal: 2}}, Direct: []DirectAction{basic("a", "d", 1)}})
	if !next.Terminal() || !out.Terminal || len(out.Admitted) != 1 || len(out.Cancelled) != 1 || !hasEvent(out.StatusEvents, "a", "ward", "battle-end") || len(next.ActiveStatuses()) != 0 || len(next.queue) != 0 || len(next.pending) != 0 || next.total != 1 {
		t.Fatal("terminal cleanup/cancellation incorrect")
	}
	if _, err := next.BeginTick(); err == nil {
		t.Fatal("terminal state accepted another tick")
	}
}

func TestSharedImmutableStateFrameAndLedger(t *testing.T) {
	c := loadExample(t)
	s := battle(t, c, cActor(c, "a", "vorren", damage.Attacker, 1, 1000, 100),
		cActor(c, "d", "iven", damage.Defender, 1, 1000, 100))
	s, _ = step(t, s, Declarations{Direct: []DirectAction{basic("a", "d", 1)}})
	if s.total != 1 || s.consumed.count() != 1 {
		t.Fatal("expected one prior admission")
	}
	f := begin(t, s)
	in := Declarations{Direct: []DirectAction{basic("a", "d", 2)}}
	n1, r1, err := f.Resolve(in)
	if err != nil {
		t.Fatal(err)
	}
	n2, r2, err := f.Resolve(in)
	if err != nil {
		t.Fatal(err)
	}
	if n1.total != 2 || n2.total != 2 || s.total != 1 || s.consumed.count() != 1 || !reflect.DeepEqual(r1, r2) {
		t.Fatal("frame branch changed consumed history/results")
	}
	// Try modifying every exported value view used by the adapter.
	actors := f.Actors()
	actors[0].HP = 0
	statuses := f.ActiveStatuses()
	statuses[0].Definition.Points = 999999
	earlier := s.ActiveStatuses()
	earlier[0].Start = 999
	if len(r2.Executed) == 0 || len(r2.Executed[0].Targets) == 0 {
		t.Fatal("missing execution witness")
	}
	r2.Executed[0].Targets[0] = "corrupted"
	r2.Admitted[0].OwnerID = "corrupted"
	n3, r3, err := f.Resolve(in)
	if err != nil || !reflect.DeepEqual(r1, r3) || !reflect.DeepEqual(n1.Actors(), n3.Actors()) || s.consumed.count() != 1 {
		t.Fatal("exported copies aliased frame or ledger")
	}
}

func TestSelectedAndWaitingStatusViewsAndPromotion(t *testing.T) {
	r := map[string]School{"strong": Kiln, "weak": Tide, "enemy": Fold}
	g := damage.Group{ID: "ward", Stage: damage.Incoming, Policy: damage.Replace, MaxStacks: 1}
	strong := Definition{ID: "strong", Op: Modify, Selector: Selector{Which: AllAllies}, Group: g.ID, FactorBPS: 5000, Priority: 80, Ticks: 2, SourceDeath: Remove}
	weak := strong
	weak.ID = "weak"
	weak.FactorBPS = 8000
	weak.Priority = 20
	weak.Ticks = 5
	c := compiled(t, []damage.Group{g}, []Definition{strong, weak}, []Binding{{ID: "s-start", Owner: "strong", When: BattleStart, Effect: strong.ID}, {ID: "w-start", Owner: "weak", When: BattleStart, Effect: weak.ID}}, r)
	s := battle(t, c, cActor(c, "s", "strong", damage.Defender, 1, 1000, 100), cActor(c, "w", "weak", damage.Defender, 2, 1000, 100), cActor(c, "e", "enemy", damage.Attacker, 1, 1000, 100))
	f := begin(t, s)
	if len(f.EligibleStatuses()) != 4 || len(f.ActiveStatuses()) != 2 || statusPresent(f.ActiveStatuses(), "w", "weak") {
		t.Fatal("waiting candidate exposed as effective")
	}
	next, r0, err := f.Resolve(Declarations{})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range r0.StatusEvents {
		if event.Status.Definition.ID == "weak" && (event.Kind != "waiting" || event.Status.Selected) {
			t.Fatal("waiting status mislabelled as applied")
		}
	}
	next, _ = step(t, next, Declarations{})
	f = begin(t, next)
	if len(f.ActiveStatuses()) != 2 || len(f.EligibleStatuses()) != 2 || !statusPresent(f.ActiveStatuses(), "w", "weak") {
		t.Fatal("waiting candidate did not promote")
	}
	found := 0
	for _, event := range f.events {
		if event.Kind == "promoted" && event.Status.Definition.ID == "weak" {
			found++
			if !event.Status.Selected || event.Status.Start != 0 || event.Status.End != 5 {
				t.Fatal("bad promotion or implicit refresh")
			}
		}
	}
	if found != 2 {
		t.Fatalf("promotion events=%d want2", found)
	}
}
func TestBasicSkillEffectReservedPair(t *testing.T) {
	c := loadExample(t)
	s := battle(t, c, cActor(c, "a", "orra", damage.Attacker, 1, 1000, 100), cActor(c, "d", "drost", damage.Defender, 1, 1000, 100))
	f := begin(t, s)
	a := basic("a", "d", 1)
	for _, bad := range []DirectAction{
		{SourceID: a.SourceID, TargetID: a.TargetID, SkillID: "legacy-skill", Ordinal: a.Ordinal, Effect: a.Effect},
		{SourceID: a.SourceID, TargetID: a.TargetID, SkillID: "basic", Ordinal: a.Ordinal, Effect: Definition{ID: "legacy-damage", Op: Damage, Channel: damage.Physical, CoefficientBPS: 10000}},
	} {
		if next, result, err := f.Resolve(Declarations{Direct: []DirectAction{bad}}); err == nil || next != nil || !reflect.DeepEqual(result, TickResult{}) {
			t.Fatal("reserved pair alias accepted")
		}
	}
	if _, _, err := f.Resolve(Declarations{Direct: []DirectAction{a}}); err != nil {
		t.Fatal("actual basic rejected")
	}
}
func TestTerminalCancelsScheduledDispelExplicitly(t *testing.T) {
	r := map[string]School{"a": Kiln, "d": Fold}
	purge := Definition{ID: "purge", Op: Dispel, Selector: Selector{Which: Self}, Removes: Modify}
	c := compiled(t, nil, []Definition{purge}, []Binding{{ID: "purge-cast", Owner: "a", When: Signature, Effect: "purge"}}, r)
	s := battle(t, c, cActor(c, "a", "a", damage.Attacker, 1, 1000, 100), cActor(c, "d", "d", damage.Defender, 1, 1, 10))
	next, out := step(t, s, Declarations{Releases: []SkillRelease{{ActorID: "a", SkillID: "purge-skill", When: Signature, Ordinal: 1}}, Direct: []DirectAction{basic("a", "d", 2)}})
	if !next.Terminal() || len(out.ScheduledDispels) != 0 || len(out.CancelledDispels) != 1 || out.CancelledDispels[0].Origin.EffectID != "purge" || out.CancelledDispels[0].AppliesAt != 1 || len(next.dispels) != 0 {
		t.Fatal("future dispel misleadingly advertised after terminal")
	}
}

func TestEffectiveModifierSuppressionThenOriginalPromotion(t *testing.T) {
	r := map[string]School{"owner": Kiln, "enemy": Fold}
	group := damage.Group{ID: "ward", Stage: damage.Incoming, Policy: damage.Replace, MaxStacks: 1}
	weak := Definition{ID: "weak", Op: Modify, Selector: Selector{Which: Self}, Group: group.ID, FactorBPS: 8000, Priority: 20, Ticks: 5, SourceDeath: Persist}
	strong := weak
	strong.ID = "strong"
	strong.FactorBPS = 5000
	strong.Priority = 80
	strong.Ticks = 2
	c := compiled(t, []damage.Group{group}, []Definition{weak, strong}, []Binding{{ID: "weak-start", Owner: "owner", When: BattleStart, Effect: weak.ID}, {ID: "strong-cast", Owner: "owner", When: Signature, Effect: strong.ID}}, r)
	s := battle(t, c, cActor(c, "o", "owner", damage.Defender, 1, 1000, 100), cActor(c, "e", "enemy", damage.Attacker, 1, 1000, 100))
	s, _ = step(t, s, Declarations{Releases: []SkillRelease{{ActorID: "o", SkillID: "strong-skill", When: Signature, Ordinal: 1}}})
	f := begin(t, s)
	if len(f.EligibleStatuses()) != 2 || len(f.ActiveStatuses()) != 1 || f.ActiveStatuses()[0].Definition.ID != "strong" {
		t.Fatal("strong status did not suppress weak")
	}
	for _, ev := range f.events {
		if ev.Status.Definition.ID == "weak" && (ev.Kind != "suppressed" || ev.Status.Selected || ev.Status.End != 5) {
			t.Fatal("suppressed weak misreported")
		}
	}
	found := false
	for _, ev := range f.events {
		if ev.Kind == "suppressed" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing suppression transition")
	}
	s, _ = step(t, s, Declarations{})
	s, _ = step(t, s, Declarations{})
	f = begin(t, s)
	if len(f.ActiveStatuses()) != 1 || f.ActiveStatuses()[0].Definition.ID != "weak" || f.ActiveStatuses()[0].Start != 0 || f.ActiveStatuses()[0].End != 5 {
		t.Fatal("weak promotion changed original interval")
	}
}
