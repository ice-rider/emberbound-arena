package world

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
)

func synthetic(t *testing.T, secondary bool) (*effects.Catalog, []Loadout) {
	t.Helper()
	roster := make(map[string]effects.School, 10)
	var loads []Loadout
	for side := damage.Attacker; side <= damage.Defender; side++ {
		for slot := uint8(1); slot <= 5; slot++ {
			name := fmt.Sprintf("hero-%d-%d", side, slot)
			roster[name] = effects.Kiln
			a := effects.Actor{Fighter: damage.Fighter{ID: name, Slot: damage.Slot{Side: side, Number: slot}, HP: 1000000, MaxHP: 1000000, Attack: 100}, HeroID: name, School: effects.Kiln}
			loads = append(loads, Loadout{Actor: a, Role: "anchor", IntervalTicks: 4, RangeBands: 1, Signature: Signature{ID: "guard-skill", Effect: "guard", Target: "front-ally", AttackBps: 10000, WindupTicks: 2, RecoveryTicks: 2}})
		}
	}
	raw := `{"catalogVersion":"effects.v1","rulesVersion":"classic-effects-v3","replayVersion":"battle.v3","rosterVersion":"roster.v1-shoal.v1-wave2.v1","groups":[],"effects":[{"id":"ward","op":"shield","selector":{"which":"self"},"priority":50,"mode":"strongest-single-hit","points":10,"ticks":5,"sourceDeath":"persist","dispellable":true}],"bindings":[{"id":"ward-start","owner":"hero-0-1","when":"battle-start","effect":"ward"}]}`
	if secondary {
		raw = `{"catalogVersion":"effects.v1","rulesVersion":"classic-effects-v3","replayVersion":"battle.v3","rosterVersion":"roster.v1-shoal.v1-wave2.v1","groups":[],"effects":[{"id":"secondary-hit","op":"damage","selector":{"which":"locked-enemy"},"priority":50,"channel":"physical","coefficientBps":10000}],"bindings":[{"id":"second-release","owner":"hero-0-1","when":"secondary","effect":"secondary-hit"}]}`
		loads[0].Secondary = &SecondarySkill{ID: "secondary", FirstReady: 0, Cooldown: 5, Windup: 1, Recovery: 1}
	}
	c, err := effects.LoadCatalog([]byte(raw), roster)
	if err != nil {
		t.Fatal(err)
	}
	return c, loads
}
func startWorld(t *testing.T, c *effects.Catalog, loads []Loadout) *State {
	t.Helper()
	s, err := New(c, loads, "0000000000000042")
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func tick(t *testing.T, s *State) (*State, TickResult) {
	t.Helper()
	n, r, err := s.Step()
	if err != nil {
		t.Fatal(err)
	}
	return n, r
}
func TestSnapshotMoveContestsAndMirror(t *testing.T) {
	views := []FighterView{
		{Actor: effects.Actor{Fighter: damage.Fighter{Slot: damage.Slot{Side: damage.Attacker, Number: 1}}, HeroID: "same"}},
		{Actor: effects.Actor{Fighter: damage.Fighter{Slot: damage.Slot{Side: damage.Defender, Number: 1}}, HeroID: "same"}},
		{Actor: effects.Actor{Fighter: damage.Fighter{Slot: damage.Slot{Side: damage.Attacker, Number: 2}}, HeroID: "other"}},
	}
	props := []moveProposal{{0, Position{6, 3}}, {1, Position{6, 3}}, {2, Position{6, 4}}}
	w := moveWinners(props, views)
	if len(w) != 1 || w[2] != (Position{6, 4}) {
		t.Fatal("exact mirror contest granted one side priority")
	}
	views[1].Actor.HeroID = "zeta"
	w = moveWinners(props, views)
	slices.Reverse(props)
	for i := range views {
		views[i].Actor.Slot.Side ^= 1
	}
	if got := moveWinners(props, views); !reflect.DeepEqual(w, got) || w[0] != (Position{6, 3}) {
		t.Fatal("move collision ranking depends on side/traversal")
	}
}
func TestAnchoredBasicLostRangeNeverRetargets(t *testing.T) {
	c, loads := synthetic(t, false)
	s := startWorld(t, c, loads)
	s.units[0].pos = Position{5, 3}
	s.units[5].pos = Position{6, 3}
	s.units[6].pos = Position{5, 4}
	next, r0 := tick(t, s)
	target := loads[5].Actor.ID
	source := loads[0].Actor.ID
	foundCast := false
	for _, e := range r0.Actions {
		if e.ActorID == source && e.Kind == Cast && e.SkillID == "basic" {
			foundCast = true
			if !reflect.DeepEqual(e.Targets, []string{target}) {
				t.Fatal("wrong lane initial target")
			}
		}
	}
	if !foundCast {
		t.Fatal("basic not declared")
	}
	// Controlled occupied-state witness: locked target moved out of reach
	// between declare and release, another enemy remains adjacent.
	next.units[5].pos = Position{9, 3}
	next, r1 := tick(t, next)
	cancelled := false
	for _, e := range r1.Actions {
		if e.ActorID == source && e.Kind == Cancel {
			cancelled = true
			if e.Reason != "out-of-range" || !reflect.DeepEqual(e.Targets, []string{target}) {
				t.Fatal("anchor lost on cancel")
			}
		}
	}
	if !cancelled {
		t.Fatal("out-of-range cancellation absent")
	}
	if next.units[0].pending != nil || next.units[0].readyAction != 4 {
		t.Fatal("cancelled cast did not clear its pending state or retain recovery")
	}
	for _, h := range r1.Effects.Damage.Hits {
		if h.SourceID == source {
			t.Fatal("invalid basic reassigned")
		}
	}
	for _, en := range r1.Effects.Energy {
		if en.ActorID == source {
			for _, intrinsic := range en.Intrinsic {
				if intrinsic.Kind == effects.BasicGain {
					t.Fatal("invalid basic earned energy")
				}
			}
		}
	}
}
func TestSignaturePriorityOverSecondaryAndExplicitCost(t *testing.T) {
	c, loads := synthetic(t, true)
	s := startWorld(t, c, loads)
	actors := s.life.Actors()
	actors[0].Energy = 100
	life, err := effects.NewState(c, actors)
	if err != nil {
		t.Fatal(err)
	}
	s.life = life
	next, r := tick(t, s)
	source := loads[0].Actor.ID
	found := false
	for _, a := range r.Actions {
		if a.ActorID == source && a.Kind == Cast {
			if a.SkillID != "guard-skill" {
				t.Fatal("secondary overtook ready primary")
			}
			found = true
		}
	}
	if !found || next.units[0].readySignature != 80 || next.units[0].readySecondary != 0 {
		t.Fatal("invalid cooldown precedence")
	}
	paid := false
	for _, d := range r.Effects.Energy {
		if d.ActorID == source && d.Stage == effects.DeclarationEnergy {
			paid = true
			if d.Before != 100 || d.After != 0 || d.Intrinsic[0].Kind != effects.SignatureCost {
				t.Fatal("invalid primary cost")
			}
		}
	}
	if !paid {
		t.Fatal("primary didn't pay at declaration")
	}
	for next.NextTick() <= 4 {
		var got TickResult
		next, got = tick(t, next)
		if got.Tick == 2 {
			for _, a := range got.Actions {
				if a.ActorID == source && a.Kind == Release && a.SkillID == "guard-skill" && a.Root == nil {
					t.Fatal("release root missing")
				}
			}
		}
		if got.Tick == 4 {
			ok := false
			for _, a := range got.Actions {
				if a.ActorID == source && a.Kind == Cast && a.SkillID == "secondary" {
					ok = true
				}
			}
			if !ok {
				t.Fatal("ready secondary did not start after recovery")
			}
		}
	}
}
func TestTimeoutTerminalAndPendingCancellation(t *testing.T) {
	c, loads := synthetic(t, false)
	for i := range loads {
		loads[i].Actor.Attack = 1
		loads[i].IntervalTicks = 25
	}
	s := startWorld(t, c, loads)
	// Actual high-HP timeline reaches the limit. Instrument final-pending
	// setup if needed so timeout cancellation itself is directly verified.
	for s.NextTick() < damage.MaxTick {
		s, _ = tick(t, s)
		if s.Terminal() {
			t.Fatal("unexpected early terminal")
		}
	}
	u := &s.units[0]
	if u.pending == nil {
		u.pending = &pendingCast{kind: basicCast, skillID: "basic", ordinal: u.ordinals[basicCast] + 1, windup: 6, recovery: 19, release: damage.MaxTick + 3, targets: []string{s.units[5].loadout.Actor.ID}}
	}
	u.pending = &pendingCast{kind: u.pending.kind, skillID: u.pending.skillID, ordinal: u.pending.ordinal, windup: u.pending.windup, recovery: u.pending.recovery, release: damage.MaxTick + 3, targets: slices.Clone(u.pending.targets)}
	next, r := tick(t, s)
	if !next.Terminal() || next.Outcome() != "draw" || next.Reason() != "time_limit" || next.NextTick() != damage.MaxTick+1 {
		t.Fatal("wrong timeout")
	}
	found := false
	for _, a := range r.Actions {
		if a.ActorID == u.loadout.Actor.ID && a.Kind == Cancel && a.Reason == "time-limit" {
			found = true
		}
	}
	if !found {
		t.Fatal("pending cast silently dropped on timeout")
	}
	if _, _, err := next.Step(); err == nil {
		t.Fatal("terminal world advanced")
	}
}

func TestAlreadyDueSignatureSurvivesSignatureStartControl(t *testing.T) {
	c, loads := synthetic(t, false)
	// Attacker rear slot3 is plumb-mark's locked opposite-rear address.
	owner, controller := 2, 5
	loads[controller].Signature = Signature{ID: "plumb-mark", Effect: "drain", Target: "opposite-rear", EnergyPoints: 25, WindupTicks: 1, RecoveryTicks: 2}
	s := startWorld(t, c, loads)
	actors := s.life.Actors()
	actors[owner].Energy = 100
	actors[controller].Energy = 100
	life, err := effects.NewState(c, actors)
	if err != nil {
		t.Fatal(err)
	}
	s.life = life
	s, r0 := tick(t, s)
	sigCost := 0
	for _, e := range r0.Effects.Energy {
		if e.Stage == effects.DeclarationEnergy {
			sigCost++
		}
	}
	if sigCost != 2 {
		t.Fatal("two simultaneous starts must both pay")
	}
	s, r1 := tick(t, s)
	if len(r1.Effects.ScheduledDispels) > 0 {
		t.Fatal("unexpected dispel")
	}
	f, err := s.life.BeginTick()
	if err != nil {
		t.Fatal(err)
	}
	if !f.SignatureBlocked(loads[owner].Actor.ID) {
		t.Fatal("legacy control not activated before due signature")
	}
	_, r2 := tick(t, s)
	released := false
	for _, a := range r2.Actions {
		if a.ActorID == loads[owner].Actor.ID && a.Kind == Release && a.SkillID == "guard-skill" {
			released = true
		}
	}
	if !released {
		t.Fatal("control cancelled previously paid due cast")
	}
	for _, e := range r2.Effects.Energy {
		if e.ActorID == loads[owner].Actor.ID && e.Stage == effects.DeclarationEnergy {
			t.Fatal("due signature paid twice")
		}
	}
}
func TestUnavailableLegacyTargetsDoNotSpendOrStartCooldown(t *testing.T) {
	c, loads := synthetic(t, false)
	loads[0].Signature = Signature{ID: "rear-guard", Effect: "guard", Target: "single-ally-rear", AttackBps: 10000, WindupTicks: 2, RecoveryTicks: 2}
	s := startWorld(t, c, loads)
	actors := s.life.Actors()
	actors[0].Energy = 100
	// Controlled pre-tick fixture: rear allies have fallen in a prior
	// authoritative lifecycle batch, front owner still ready at 100.
	for i := 2; i <= 4; i++ {
		actors[i].HP = 1
	}
	life, err := effects.NewState(c, actors)
	if err != nil {
		t.Fatal(err)
	}
	f, err := life.BeginTick()
	if err != nil {
		t.Fatal(err)
	}
	var direct []effects.DirectAction
	for i := 2; i <= 4; i++ {
		direct = append(direct, effects.DirectAction{SourceID: actors[5].ID, TargetID: actors[i].ID, SkillID: "basic", Ordinal: uint32(i), Effect: effects.Definition{ID: "basic", Op: effects.Damage, Channel: damage.Physical, CoefficientBPS: damage.Basis}})
	}
	s.life, _, err = f.Resolve(effects.Declarations{Direct: direct})
	if err != nil {
		t.Fatal(err)
	}
	next, r := tick(t, s)
	for _, a := range r.Actions {
		if a.ActorID == actors[0].ID && a.SkillID == "rear-guard" && a.Kind == Cast {
			t.Fatal("cast with no legal rear target")
		}
	}
	for _, e := range r.Effects.Energy {
		if e.ActorID == actors[0].ID && e.Stage == effects.DeclarationEnergy {
			t.Fatal("no target spent energy")
		}
	}
	if next.units[0].readySignature != 0 {
		t.Fatal("no target consumed cooldown")
	}
}
func TestRealSecondaryReleaseConsumesNoSignatureCost(t *testing.T) {
	c, loads := synthetic(t, true)
	s := startWorld(t, c, loads)
	s, r0 := tick(t, s)
	if len(r0.Actions) == 0 {
		t.Fatal("missing actions")
	}
	owner := loads[0].Actor.ID
	var cast ActionEvent
	for _, a := range r0.Actions {
		if a.ActorID == owner && a.Kind == Cast && a.SkillID == "secondary" {
			cast = a
		}
	}
	if cast.Ordinal != 1 || len(cast.Targets) != 1 {
		t.Fatal("ready secondary not declared")
	}
	_, r1 := tick(t, s)
	for _, e := range r1.Effects.Energy {
		if e.ActorID == owner && e.Stage == effects.DeclarationEnergy {
			t.Fatal("secondary charged signature cost")
		}
	}
	found := false
	for _, a := range r1.Actions {
		if a.ActorID == owner && a.Kind == Release && a.SkillID == "secondary" {
			found = true
			if !reflect.DeepEqual(a.Targets, cast.Targets) || a.Root == nil {
				t.Fatal("secondary retargeted or lacks root")
			}
		}
	}
	if !found {
		t.Fatal("missing true authored secondary release")
	}
	for _, h := range r1.Effects.Damage.Hits {
		if h.SourceID == owner && h.SkillID == "secondary" && h.EffectID == "secondary-hit" {
			return
		}
	}
	t.Fatal("authored secondary not actually executed by resolver")
}

// Exercise actual declaration and release through the world, not copied
// presentation objects alone. Save independent encoded witnesses before
// mutation so an alias shared by both branches cannot make them agree.
func TestWorldBranchPresentationIsDetached(t *testing.T) {
	c, loads := synthetic(t, false)
	start := startWorld(t, c, loads)
	start.units[0].pos = Position{5, 3}
	start.units[5].pos = Position{6, 3}
	encode := func(v any) string {
		t.Helper()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	startView := encode(start.View())
	left, leftCast := tick(t, start)
	right, rightCast := tick(t, start)
	expectedCast := encode(rightCast)
	if encode(leftCast) != expectedCast {
		t.Fatal("forks diverged at declaration")
	}
	afterRight, rightRelease := tick(t, right)
	expectedRelease, expectedAfter := encode(rightRelease), encode(afterRight.View())
	_, following := tick(t, afterRight)
	expectedFollowing := encode(following)

	mutatedCast := false
	for i := range leftCast.Actions {
		e := &leftCast.Actions[i]
		if e.Kind == Cast && e.ActorID == loads[0].Actor.ID && len(e.Targets) > 0 {
			e.Targets[0] = "invalid-target"
			mutatedCast = true
		}
	}
	if !mutatedCast {
		t.Fatal("fixture did not emit a mutable target witness")
	}
	view := left.View()
	view[0].Actor.HP = 0
	view[0].Position = Position{-1, -1}
	if encode(start.View()) != startView || encode(rightCast) != expectedCast {
		t.Fatal("cast mutation leaked to predecessor or sibling")
	}
	replay, replayCast := tick(t, start)
	if encode(replayCast) != expectedCast || encode(replay.View()) != encode(right.View()) {
		t.Fatal("predecessor no longer re-resolves identically")
	}

	afterLeft, leftRelease := tick(t, left)
	if encode(leftRelease) != expectedRelease || encode(afterLeft.View()) != expectedAfter {
		t.Fatal("cast presentation mutated pending target")
	}
	mutatedRelease, mutatedKey := false, false
	for i := range leftRelease.Actions {
		e := &leftRelease.Actions[i]
		if e.Kind == Release && e.ActorID == loads[0].Actor.ID && e.Root != nil && len(e.Targets) > 0 {
			e.Targets[0] = "another-invalid-target"
			e.Root.Ordinal++
			mutatedRelease = true
		}
	}
	for i := range leftRelease.Effects.Energy {
		for j := range leftRelease.Effects.Energy[i].Intrinsic {
			k := leftRelease.Effects.Energy[i].Intrinsic[j].Key
			if k != nil && k.PathLen > 0 {
				k.Root.Ordinal++
				k.Path[0].EffectID = "corrupted"
				mutatedKey = true
			}
		}
	}
	if !mutatedRelease || !mutatedKey {
		t.Fatal("fixture did not emit a root and intrinsic causal key")
	}
	if encode(rightRelease) != expectedRelease || encode(afterLeft.View()) != expectedAfter {
		t.Fatal("release evidence mutation leaked to state or sibling")
	}
	fresh, freshRelease := tick(t, left)
	if encode(freshRelease) != expectedRelease || encode(fresh.View()) != expectedAfter {
		t.Fatal("release could not be re-resolved after result mutation")
	}
	_, followLeft := tick(t, afterLeft)
	if encode(followLeft) != expectedFollowing {
		t.Fatal("mutated evidence changed future branch")
	}
}
