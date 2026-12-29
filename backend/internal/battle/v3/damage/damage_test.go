package damage

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func readFixture[T any](t *testing.T, name string) T {
	t.Helper()
	var out T
	raw, err := os.ReadFile("../../../../../contracts/battle/v3/examples/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func fighter(side Side, number uint8) Fighter {
	prefix := "a"
	if side == Defender {
		prefix = "d"
	}
	return Fighter{ID: fmt.Sprintf("%s%d", prefix, number), Slot: Slot{Side: side, Number: number}, HP: 100, MaxHP: 100, Attack: 10000}
}

func directKey(source, target Fighter, skill, effect string, tick, ordinal uint32) ActionKey {
	return ActionKey{Root: RootAction{Owner: source.Slot, Kind: Cast, Tick: tick, SkillID: skill, Ordinal: ordinal}, PathLen: 1,
		Path: [MaxPath]ActionStep{{Token: ActionToken{Kind: Direct}, EffectID: effect, EmitterRole: Ally, EmitterSlot: source.Slot.Number,
			TargetRole: relative(source.Slot.Side, target.Slot.Side), TargetSlot: target.Slot.Number}}}
}

func origin(source, target Fighter, skill, effect string, tick, ordinal uint32) Origin {
	return Origin{Key: directKey(source, target, skill, effect, tick, ordinal), SourceID: source.ID, TargetID: target.ID, SkillID: skill, EffectID: effect}
}

func hit(source, target Fighter, amount int64, tick, ordinal uint32) DamageIntent {
	return DamageIntent{Origin: origin(source, target, "basic", "basic", tick, ordinal), Channel: Physical, CoefficientBPS: amount}
}

func guard(source, target Fighter, effect string, points int64, priority uint8, start, end, ordinal uint32) Shield {
	return Shield{Key: directKey(source, target, effect, effect, start, ordinal), SourceID: source.ID, TargetID: target.ID,
		EffectID: effect, SkillID: effect, StartTick: start, EndTick: end, Points: points, Priority: priority, Mode: StrongestSingleHit}
}

func mod(source, target Fighter, group, effect string, factor int64, priority uint8, start, ordinal uint32) Modifier {
	return Modifier{Key: directKey(source, target, effect, effect, start, ordinal), SourceID: source.ID, TargetID: target.ID,
		EffectID: effect, SkillID: effect, GroupID: group, FactorBPS: factor, Priority: priority, StartTick: start, EndTick: start + 100}
}

func snapshot(t testing.TB, in SnapshotInput) *Snapshot {
	t.Helper()
	s, err := NewSnapshot(in)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func resolve(t testing.TB, s *Snapshot, d []DamageIntent, h []HealIntent) Result {
	t.Helper()
	r, err := ResolveBatch(s, d, h)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type numericVector struct {
	Name                                        string
	Attack, CoefficientBPS, Defense, Resistance int64
	Channel                                     Channel
	Outgoing, Incoming                          []int64
	Shield, Unshielded, Absorbed, HPIntent      int64
}

func numericInput(v numericVector) (SnapshotInput, DamageIntent) {
	a, d := fighter(Attacker, 1), fighter(Defender, 1)
	a.Attack = v.Attack
	d.Defense, d.Resistance = v.Defense, v.Resistance
	in := SnapshotInput{Tick: 8, Fighters: []Fighter{a, d}}
	for i, list := range [][]int64{v.Outgoing, v.Incoming} {
		stage, source := Outgoing, a
		if i == 1 {
			stage, source = Incoming, d
		}
		for j, factor := range list {
			id := fmt.Sprintf("group-%d-%d", i, j)
			in.Groups = append(in.Groups, Group{ID: id, Stage: stage, Policy: Replace, MaxStacks: 1})
			in.Modifiers = append(in.Modifiers, mod(source, source, id, id, factor, 50, 1, uint32(j+1)))
		}
	}
	if v.Shield > 0 {
		in.Shields = []Shield{guard(d, d, "ward", v.Shield, 50, 1, 10, 1)}
	}
	attack := hit(a, d, v.CoefficientBPS, 8, 1)
	attack.Channel = v.Channel
	return in, attack
}

func TestNumericContract(t *testing.T) {
	for _, v := range readFixture[[]numericVector](t, "damage-vectors.json") {
		t.Run(v.Name, func(t *testing.T) {
			in, d := numericInput(v)
			r := resolve(t, snapshot(t, in), []DamageIntent{d}, nil)
			got := r.Hits[0]
			if got.Unshielded != v.Unshielded || got.Absorbed != v.Absorbed || got.HPIntent != v.HPIntent {
				t.Fatalf("damage got %d/%d/%d, want %d/%d/%d", got.Unshielded, got.Absorbed, got.HPIntent, v.Unshielded, v.Absorbed, v.HPIntent)
			}
		})
	}
}

type fixtureGuard struct {
	ID, EffectID, SourceDeath string
	SourceSlot, Priority      uint8
	Points                    int64
	Start, End, Ordinal       uint32
	SourceAlive, Dispellable  bool
}
type fixtureHit struct {
	ID     string
	Amount int64
	Rank   []json.RawMessage
}
type batchVector struct {
	Name                 string
	Tick                 uint32
	StartHP, MaxHP, Heal int64
	DispelShield         bool
	Guards               []fixtureGuard
	Hits                 []fixtureHit
	Expected             struct {
		Winner           string
		Absorbed, Losses map[string]int64
		HP               int64
		Reasons          map[string]string
	}
}
type fixtureReaction struct {
	Batches map[string]struct {
		Tick                             uint32
		StartHP, MaxHP, Heal             int64
		DispelShield                     bool
		Guards                           []fixtureGuard
		Hits                             []fixtureHit
		ExpectedHP                       int64
		ExpectedLosses, ExpectedAbsorbed map[string]int64
	}
}

func decode[T any](t *testing.T, raw json.RawMessage) T {
	t.Helper()
	var x T
	if err := json.Unmarshal(raw, &x); err != nil {
		t.Fatal(err)
	}
	return x
}

func fixtureOrigin(t *testing.T, h fixtureHit, target Fighter) Origin {
	t.Helper()
	x := h.Rank
	src := fighter(Attacker, decode[uint8](t, x[0]))
	rootSide := Attacker
	if decode[Relation](t, x[3]) == Ally {
		rootSide = target.Slot.Side
	}
	k := ActionKey{Root: RootAction{Owner: Slot{Side: rootSide, Number: decode[uint8](t, x[4])},
		Kind: decode[RootKind](t, x[5]), Tick: decode[uint32](t, x[6]), SkillID: decode[string](t, x[7]), Ordinal: decode[uint32](t, x[8])}}
	path := decode[[][]json.RawMessage](t, x[9])
	k.PathLen = uint8(len(path))
	for i, p := range path {
		k.Path[i] = ActionStep{Token: ActionToken{Kind: decode[TokenKind](t, p[0]), BindingID: decode[string](t, p[1])},
			EffectID: decode[string](t, p[2]), EmitterRole: decode[Relation](t, p[3]), EmitterSlot: decode[uint8](t, p[4]),
			TargetRole: decode[Relation](t, p[5]), TargetSlot: decode[uint8](t, p[6]), PeriodOrdinal: decode[uint32](t, p[7])}
	}
	return Origin{Key: k, SourceID: src.ID, TargetID: target.ID, SkillID: decode[string](t, x[1]), EffectID: decode[string](t, x[2])}
}

func eachPermutation[T any](values []T, fn func([]T)) {
	values = slices.Clone(values)
	var visit func(int)
	visit = func(i int) {
		if i == len(values) {
			fn(values)
			return
		}
		for j := i; j < len(values); j++ {
			values[i], values[j] = values[j], values[i]
			visit(i + 1)
			values[i], values[j] = values[j], values[i]
		}
	}
	visit(0)
}

func fixtureBatch(t *testing.T, v batchVector, guards []fixtureGuard, hits []fixtureHit) (*Snapshot, Result, map[ActionKey]string, map[ActionKey]string, map[string]string) {
	t.Helper()
	// Fixture adapter represents lifecycle's eligibility boundary. Expiry,
	// source-death, dispel, pending activation and queues are #140, not
	// simulated by this damage test. The actual arbitration/HP is pure Go.
	target := fighter(Defender, 4)
	for _, h := range hits {
		path := decode[[][]json.RawMessage](t, h.Rank[9])
		if len(path) > 0 {
			target = fighter(Defender, decode[uint8](t, path[len(path)-1][6]))
		}
	}
	target.HP, target.MaxHP = v.StartHP, v.MaxHP
	in := SnapshotInput{Tick: v.Tick}
	for side := Attacker; side <= Defender; side++ {
		for j := uint8(1); j <= 5; j++ {
			f := fighter(side, j)
			if f.ID == target.ID {
				f = target
			}
			for _, g := range guards {
				if side == Defender && g.SourceSlot == j && !g.SourceAlive {
					f.HP = 0
				}
			}
			in.Fighters = append(in.Fighters, f)
		}
	}
	guardIDs, hitIDs := make(map[ActionKey]string), make(map[ActionKey]string)
	reasons := make(map[string]string)
	for _, g := range guards {
		switch {
		case g.Start > v.Tick:
			continue
		case g.End <= v.Tick:
			reasons[g.ID] = "expired"
		case !g.SourceAlive && g.SourceDeath == "remove":
			reasons[g.ID] = "source-ko"
		case g.Start < v.Tick && g.Dispellable && v.DispelShield:
			reasons[g.ID] = "dispelled"
		default:
			sh := guard(fighter(Defender, g.SourceSlot), target, g.EffectID, g.Points, g.Priority, g.Start, g.End, g.Ordinal)
			guardIDs[sh.Key] = g.ID
			in.Shields = append(in.Shields, sh)
		}
	}
	var intents []DamageIntent
	immune := false
	for _, h := range hits {
		o := fixtureOrigin(t, h, target)
		hitIDs[o.Key] = h.ID
		if h.Amount == 0 {
			immune = true
		}
		intents = append(intents, DamageIntent{Origin: o, Channel: Physical, CoefficientBPS: max(1, h.Amount)})
	}
	if immune {
		for _, h := range hits {
			if h.Amount != 0 {
				t.Fatal("mixed zero/nonzero oracle requires explicit factors")
			}
		}
		in.Groups = []Group{{ID: "immune", Stage: Incoming, Policy: Replace, MaxStacks: 1}}
		in.Modifiers = []Modifier{mod(target, target, "immune", "immune", 0, 50, 1, 1)}
	}
	var heals []HealIntent
	if v.Heal > 0 {
		heals = []HealIntent{{Origin: origin(target, target, "heal", "heal", v.Tick, 1), CoefficientBPS: v.Heal}}
	}
	s := snapshot(t, in)
	r := resolve(t, s, intents, heals)
	return s, r, guardIDs, hitIDs, reasons
}

func TestBatchContract(t *testing.T) {
	total := 0
	for _, v := range readFixture[[]batchVector](t, "batch-vectors.json") {
		t.Run(v.Name, func(t *testing.T) {
			eachPermutation(v.Guards, func(gs []fixtureGuard) {
				eachPermutation(v.Hits, func(hs []fixtureHit) {
					total++
					s, r, guardIDs, hitIDs, reasons := fixtureBatch(t, v, gs, hs)
					winner := ""
					if r.Targets[0].AfterHP != v.Expected.HP {
						t.Fatalf("HP %d want %d", r.Targets[0].AfterHP, v.Expected.HP)
					}
					if sh := s.units[r.Targets[0].TargetID].shield; sh != nil {
						winner = guardIDs[sh.Key]
					}
					for _, sh := range s.ReplacedShields() {
						reasons[guardIDs[sh.Key]] = "replaced"
					}
					for _, sh := range r.ConsumedShields {
						reasons[guardIDs[sh.Key]] = "depleted"
					}
					losses, absorbed := make(map[string]int64), make(map[string]int64)
					for _, h := range r.Hits {
						if h.ActualLoss > 0 {
							losses[hitIDs[h.Key]] = h.ActualLoss
						}
						if h.Absorbed > 0 {
							absorbed[hitIDs[h.Key]] = h.Absorbed
						}
					}
					if winner != v.Expected.Winner || !reflect.DeepEqual(losses, v.Expected.Losses) ||
						!reflect.DeepEqual(absorbed, v.Expected.Absorbed) || !reflect.DeepEqual(reasons, v.Expected.Reasons) {
						t.Fatalf("got winner=%s losses=%v absorbed=%v reasons=%v want %+v", winner, losses, absorbed, reasons, v.Expected)
					}
				})
			})
		})
	}
	if total != 45 {
		t.Fatalf("permutation count %d (fixture revision changed?)", total)
	}
}

func TestReactionInputsContract(t *testing.T) {
	// Test the underlying 3 batch witnesses, not #140 queue admission.
	f := readFixture[fixtureReaction](t, "reaction-vectors.json")
	for name, v := range f.Batches {
		t.Run(name, func(t *testing.T) {
			_, r, _, hitIDs, _ := fixtureBatch(t, batchVector{Tick: v.Tick, StartHP: v.StartHP, MaxHP: v.MaxHP, Heal: v.Heal, DispelShield: v.DispelShield}, v.Guards, v.Hits)
			losses, absorbed := make(map[string]int64), make(map[string]int64)
			for _, h := range r.Hits {
				if h.ActualLoss > 0 {
					losses[hitIDs[h.Key]] = h.ActualLoss
				}
				if h.Absorbed > 0 {
					absorbed[hitIDs[h.Key]] = h.Absorbed
				}
			}
			if r.Targets[0].AfterHP != v.ExpectedHP || !reflect.DeepEqual(losses, v.ExpectedLosses) || !reflect.DeepEqual(absorbed, v.ExpectedAbsorbed) {
				t.Fatalf("got hp=%d losses=%v absorbed=%v", r.Targets[0].AfterHP, losses, absorbed)
			}
			if name == "all-zero" && (len(r.Hits) != 2 || r.Hits[0].Unshielded == 0 || r.Hits[1].Unshielded == 0 || r.Targets[0].PrimaryLoss != nil || hitIDs[r.Hits[0].Key] != "alpha") {
				t.Fatal("resolved/actual-loss distinction or canonical parent input lost")
			}
		})
	}
}

func exactPotential(attack, coefficient, mitigation int64, out, in []Modifier) int64 {
	prod := func(ms []Modifier) *big.Rat {
		r := big.NewRat(1, 1)
		for _, m := range ms {
			r.Mul(r, big.NewRat(m.FactorBPS, Basis))
		}
		if r.Cmp(big.NewRat(4, 1)) > 0 {
			return big.NewRat(4, 1)
		}
		return r
	}
	r := big.NewRat(attack*coefficient, 100*(100+mitigation))
	r.Mul(r, prod(out))
	r.Mul(r, prod(in))
	return new(big.Int).Quo(r.Num(), r.Denom()).Int64()
}
func factors(vs ...int64) []Modifier {
	out := make([]Modifier, len(vs))
	for i, v := range vs {
		out[i].FactorBPS = v
	}
	return out
}
func TestExactBoundedArithmetic(t *testing.T) {
	near := make([]int64, 128)
	for i := range near {
		near[i] = 9999
	}
	for _, v := range []struct {
		out, in       []Modifier
		defense, want int64
	}{
		{factors(11111, 15555), nil, 0, 17283160},
		{factors(near...), nil, 0, 9872809},
		{factors(near...), nil, 1000000, 987},
		{factors(20000, 20000, 20000, 5000), factors(20000, 20000), 0, MaxHit},
	} {
		var scratch arithmeticScratch
		if got := scratch.potential(MaxStat, MaxCoefficientBPS, v.defense, stageProduct(v.out), stageProduct(v.in)); got != v.want {
			t.Fatalf("large exact arithmetic got %d want %d", got, v.want)
		}
	}
	// Deterministic broad oracle, including many coprime near-unity values
	// which force multiprecision despite a moderate final ratio.
	rng := rand.New(rand.NewPCG(661, 139))
	var scratch arithmeticScratch
	for caseNo := 0; caseNo < 500; caseNo++ {
		size := rng.IntN(MaxFactors + 1)
		values := make([]Modifier, size)
		for i := range values {
			values[i].FactorBPS = int64(rng.IntN(int(MaxFactorBPS + 1)))
			if caseNo%2 == 0 {
				values[i].FactorBPS = int64(9900 + rng.IntN(201))
			}
		}
		split := rng.IntN(size + 1)
		out, in := values[:split], values[split:]
		attack, coeff, def := 1+rng.Int64N(MaxStat), 1+rng.Int64N(MaxCoefficientBPS), rng.Int64N(MaxStat+1)
		want := exactPotential(attack, coeff, def, out, in)
		got := scratch.potential(attack, coeff, def, stageProduct(out), stageProduct(in))
		if got != want || got < 0 || got > MaxHit {
			t.Fatalf("oracle case %d got %d want %d", caseNo, got, want)
		}
		slices.Reverse(out)
		slices.Reverse(in)
		if again := scratch.potential(attack, coeff, def, stageProduct(out), stageProduct(in)); again != got {
			t.Fatalf("permutation case %d got %d want %d", caseNo, again, got)
		}
		if harder := scratch.potential(attack, coeff, def+1, stageProduct(out), stageProduct(in)); harder > got {
			t.Fatal("defense increased damage")
		}
	}
}

func TestStackingTeamAndOutgoing(t *testing.T) {
	a, a2, d, d2 := fighter(Attacker, 1), fighter(Attacker, 2), fighter(Defender, 1), fighter(Defender, 2)
	a.Attack, d.Attack = 100, 100
	in := SnapshotInput{Tick: 8, Fighters: []Fighter{a, a2, d, d2},
		Groups: []Group{{"aura", Incoming, Replace, 1}, {"personal", Incoming, Replace, 1}, {"weak", Outgoing, Stack, 2}},
		Modifiers: []Modifier{
			mod(d, d, "aura", "team-ward", 5000, 50, 1, 1), mod(d2, d, "aura", "team-ward", 5000, 50, 1, 2),
			mod(d, d2, "aura", "team-ward", 5000, 50, 1, 3), mod(d, d, "personal", "focus-ward", 5000, 50, 1, 4),
			mod(d, a, "weak", "weak-a", 5000, 50, 1, 5), mod(d, a, "weak", "weak-a", 5000, 50, 2, 6),
			mod(d2, a, "weak", "weak-b", 20000, 70, 1, 7), mod(d2, a, "weak", "weak-z", 20000, 1, 1, 8),
		}, Shields: []Shield{guard(d, d, "ward", 10, 50, 1, 10, 1)}}
	damages := []DamageIntent{hit(a, d, 10000, 8, 1), hit(a, d2, 10000, 8, 2), hit(d, a, 10000, 8, 3)}
	// d gets 100*.5*2*.5*.5 -10 =15; d2 gets 50; enemy a isn't
	// covered by d's wards and d isn't weakened by its own debuff.
	s := snapshot(t, in)
	r := resolve(t, s, damages, nil)
	want := map[string]int64{a.ID: 100, d.ID: 15, d2.ID: 50}
	for _, h := range r.Hits {
		if h.HPIntent != want[h.TargetID] {
			t.Fatalf("target %s got %d", h.TargetID, h.HPIntent)
		}
	}
	if len(s.units[a.ID].outgoing.modifiers) != 2 || s.units[a.ID].outgoing.modifiers[0].StartTick != 2 || len(s.units[d.ID].incoming.modifiers) != 2 {
		t.Fatal("stack/refresh winners wrong")
	}
	// Snapshot is detached from caller's mutable slices, and result evidence
	// must not alias cached snapshot or other resolutions.
	slices.Reverse(in.Fighters)
	slices.Reverse(in.Modifiers)
	slices.Reverse(in.Groups)
	slices.Reverse(damages)
	again := resolve(t, snapshot(t, in), damages, nil)
	if !reflect.DeepEqual(r, again) {
		t.Fatal("input order changed result")
	}
	in.Modifiers[0].FactorBPS = 0
	for i := range again.Hits {
		if again.Hits[i].Incoming.Len() > 0 {
			detached := again.Hits[i].Incoming.Copy()
			detached[0].FactorBPS = 0
			if again.Hits[i].Incoming.At(0).FactorBPS == 0 {
				t.Fatal("modifier proof aliases detached copy")
			}
		}
		if again.Hits[i].Shield != nil {
			again.Hits[i].Shield.Points = 0
		}
	}
	if after := resolve(t, s, damages, nil); !reflect.DeepEqual(r, after) {
		t.Fatal("snapshot changed through input/output aliasing")
	}
}

func TestMirrorAndMutualKO(t *testing.T) {
	a, a2, d, d2 := fighter(Attacker, 1), fighter(Attacker, 2), fighter(Defender, 1), fighter(Defender, 2)
	in := SnapshotInput{Tick: 8, Fighters: []Fighter{a, a2, d, d2}, Shields: []Shield{guard(d2, d, "ward", 10, 50, 1, 10, 1)}}
	hits := []DamageIntent{hit(a, d, 100, 8, 1), hit(a2, d, 100, 8, 2), hit(d, a, 100, 8, 1)}
	r := resolve(t, snapshot(t, in), hits, nil)
	if len(r.Targets) != 2 || !r.Targets[0].Knockout || !r.Targets[1].Knockout {
		t.Fatal("mutual KO lost")
	}
	for i := range in.Fighters {
		in.Fighters[i].Slot.Side ^= 1
	}
	in.Shields[0].Key.Root.Owner.Side ^= 1
	for i := range hits {
		hits[i].Key.Root.Owner.Side ^= 1
	}
	m := resolve(t, snapshot(t, in), hits, nil)
	for i, h := range m.Hits {
		old := r.Hits[i]
		if h.SourceID != old.SourceID || h.TargetID != old.TargetID || h.Absorbed != old.Absorbed ||
			h.HPIntent != old.HPIntent || h.ActualLoss != old.ActualLoss {
			t.Fatal("side reflection changed outcome/attribution")
		}
	}
}

func TestFrozenDoTUsesOldOutgoing(t *testing.T) {
	a, d, d2 := fighter(Attacker, 1), fighter(Defender, 1), fighter(Defender, 2)
	a.Attack = 100
	groups := []Group{{"weak", Outgoing, Replace, 1}, {"ward", Incoming, Replace, 1}}
	start := snapshot(t, SnapshotInput{Tick: 2, Fighters: []Fighter{a, d, d2}, Groups: groups,
		Modifiers: []Modifier{mod(a, a, "weak", "weak", 5000, 50, 1, 1)}})
	app := directKey(a, d, "dot-skill", "dot", 2, 2)
	frozen, err := start.FreezeOffense(a.ID, d.ID, "dot-skill", "dot", app, Physical, 10000)
	if err != nil {
		t.Fatal(err)
	}
	// Source is now KO; new attack value and outgoing modifier are irrelevant.
	a.HP, a.Attack = 0, 2000
	d.Defense = 100
	now := snapshot(t, SnapshotInput{Tick: 7, Fighters: []Fighter{a, d, d2}, Groups: groups,
		Modifiers: []Modifier{mod(d, d, "ward", "ward", 5000, 50, 6, 1)}, Shields: []Shield{guard(d, d, "ten", 10, 50, 6, 9, 2)}})
	k := app
	k.Path[0].PeriodOrdinal = 1
	in := DamageIntent{Origin: Origin{Key: k, SourceID: a.ID, TargetID: d.ID, SkillID: "dot-skill", EffectID: "dot", ParentEventID: "release"}, Channel: Physical, CoefficientBPS: 10000, Frozen: frozen}
	got := resolve(t, now, []DamageIntent{in}, nil).Hits[0]
	if got.Attack != 100 || got.Unshielded != 12 || got.Absorbed != 10 || got.HPIntent != 2 || got.FrozenApplication == nil || *got.FrozenApplication != app {
		t.Fatalf("frozen result unexpected: %d/%d/%d", got.Attack, got.Unshielded, got.HPIntent)
	}
	in.TargetID = d2.ID
	in.Key.Path[0].TargetSlot = d2.Slot.Number
	if _, err := ResolveBatch(now, []DamageIntent{in}, nil); err == nil {
		t.Fatal("periodic effect redirected")
	}
}

func TestOverflowAndBounds(t *testing.T) {
	a, d := fighter(Attacker, 1), fighter(Defender, 1)
	a.Attack = MaxStat
	in := SnapshotInput{Tick: 8, Fighters: []Fighter{a, d}}
	for i, stage := range []Stage{Outgoing, Outgoing, Incoming, Incoming} {
		id := fmt.Sprintf("group-%d", i)
		owner := a
		if stage == Incoming {
			owner = d
		}
		in.Groups = append(in.Groups, Group{id, stage, Replace, 1})
		in.Modifiers = append(in.Modifiers, mod(owner, owner, id, id, 20000, 50, 1, uint32(i)))
	}
	var hits []DamageIntent
	for i := uint32(1); i <= 14; i++ {
		hits = append(hits, hit(a, d, MaxCoefficientBPS, 8, i))
	}
	s := snapshot(t, in)
	r := resolve(t, s, hits, nil)
	if r.Targets[0].Damage != 2240000000 || r.Targets[0].AfterHP != 0 {
		t.Fatal("int32 overflow or clamp failure")
	}
	bad := slices.Clone(hits)
	bad = append(bad, bad[0])
	if got, err := ResolveBatch(s, bad, nil); err == nil || len(got.Hits) != 0 {
		t.Fatal("duplicate intent published partial result")
	}
	if _, err := addNonNegative(math.MaxInt64, 1); err == nil {
		t.Fatal("int64 overflow accepted")
	}
	hits[0].CoefficientBPS = MaxCoefficientBPS + 1
	if _, err := ResolveBatch(s, hits, nil); err == nil {
		t.Fatal("invalid coefficient accepted")
	}
	in.Modifiers[0].FactorBPS = MaxFactorBPS + 1
	if _, err := NewSnapshot(in); err == nil {
		t.Fatal("invalid factor accepted")
	}
}

func TestTokenTagsAndInvalidBoundary(t *testing.T) {
	a, d := fighter(Attacker, 1), fighter(Defender, 1)
	s := snapshot(t, SnapshotInput{Tick: 8, Fighters: []Fighter{a, d}})
	base := hit(a, d, 1, 8, 1)
	other := base
	other.Key.Path[0].Token = ActionToken{Kind: Binding, BindingID: "direct"}
	result := resolve(t, s, []DamageIntent{base, other}, nil)
	if len(result.Hits) != 2 || result.Hits[0].Key.Path[0].Token.Kind != Binding {
		t.Fatal("typed token collision/order")
	}
	for _, tok := range []ActionToken{{Kind: Direct, BindingID: "direct"}, {Kind: Binding}, {Kind: "basic"}} {
		bad := base
		bad.Key.Path[0].Token = tok
		if _, err := ResolveBatch(s, []DamageIntent{bad}, nil); err == nil {
			t.Fatalf("invalid token %+v accepted", tok)
		}
	}
	future := guard(d, d, "ward", 10, 50, 9, 20, 1)
	if _, err := NewSnapshot(SnapshotInput{Tick: 8, Fighters: []Fighter{a, d}, Shields: []Shield{future}}); err == nil || !strings.Contains(err.Error(), "eligible") {
		t.Fatal("future guard admitted to current snapshot")
	}
}

func TestSeededBatchInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(424242, 139))
	for i := 0; i < 100; i++ {
		a, a2, d := fighter(Attacker, 1), fighter(Attacker, 2), fighter(Defender, 1)
		d.HP = int64(1 + rng.IntN(100))
		in := SnapshotInput{Tick: 8, Fighters: []Fighter{a, a2, d},
			Shields: []Shield{guard(d, d, "ward", int64(1+rng.IntN(100)), 50, 1, 10, 1)}}
		var hits []DamageIntent
		size := 1 + rng.IntN(20)
		for j := 1; j <= size; j++ {
			source := a
			if j%2 == 0 {
				source = a2
			}
			hits = append(hits, hit(source, d, int64(1+rng.IntN(200)), 8, uint32(j)))
		}
		heals := []HealIntent{{Origin: origin(d, d, "heal", "heal", 8, 1), CoefficientBPS: int64(1 + rng.IntN(200))}}
		s := snapshot(t, in)
		r := resolve(t, s, hits, heals)
		delta := r.Targets[0]
		var damages, losses int64
		absorbedHits := 0
		for _, h := range r.Hits {
			if h.HPIntent != h.Unshielded-h.Absorbed || h.Absorbed < 0 || h.ActualLoss < 0 || h.ActualLoss > h.HPIntent {
				t.Fatal("bad attribution")
			}
			damages += h.HPIntent
			losses += h.ActualLoss
			if h.Absorbed > 0 {
				absorbedHits++
				if h.Absorbed != min(in.Shields[0].Points, h.Unshielded) {
					t.Fatal("wrong absorption")
				}
			}
		}
		expected := min(d.MaxHP, max(0, d.HP+heals[0].CoefficientBPS-damages))
		if delta.AfterHP != expected || losses != max(0, d.HP-expected) || absorbedHits != 1 || len(r.ConsumedShields) != 1 || delta.Damage != damages {
			t.Fatal("batch invariant violated")
		}
		rng.Shuffle(len(hits), func(x, y int) { hits[x], hits[y] = hits[y], hits[x] })
		if got := resolve(t, s, hits, heals); !reflect.DeepEqual(got, r) {
			t.Fatal("permutation changed complete batch")
		}
	}
}

func TestFallenTargetsDoNotRevive(t *testing.T) {
	a, d, d2 := fighter(Attacker, 1), fighter(Defender, 1), fighter(Defender, 2)
	d.HP = 0
	s := snapshot(t, SnapshotInput{Tick: 8, Fighters: []Fighter{a, d, d2}})
	r := resolve(t, s, []DamageIntent{hit(a, d, 100, 8, 1)}, []HealIntent{{Origin: origin(d2, d, "heal", "heal", 8, 1), CoefficientBPS: 100}})
	if len(r.Hits) != 0 || len(r.Heals) != 0 || len(r.Targets) != 0 {
		t.Fatal("fallen target changed")
	}
}

// Periodic intent kind, identity and authored parameters must all be checked
// BEFORE a dead source/target shortcut and before any result can be published.
func TestPeriodicProofRequiredBeforeKOSkip(t *testing.T) {
	a, d := fighter(Attacker, 1), fighter(Defender, 1)
	a.Attack = 100
	start := snapshot(t, SnapshotInput{Tick: 2, Fighters: []Fighter{a, d}})
	app := directKey(a, d, "dot-skill", "dot", 2, 2)
	frozen, err := start.FreezeOffense(a.ID, d.ID, "dot-skill", "dot", app, Physical, 5000)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct {
		name    string
		channel Channel
		coeff   int64
	}{{"bad channel", "invalid", 5000}, {"zero coeff", Physical, 0}, {"large coeff", Physical, MaxCoefficientBPS + 1}} {
		t.Run(bad.name, func(t *testing.T) {
			if _, err := start.FreezeOffense(a.ID, d.ID, "dot-skill", "dot", app, bad.channel, bad.coeff); err == nil {
				t.Fatal("bad authored definition accepted")
			}
		})
	}
	k := app
	k.Path[0].PeriodOrdinal = 1
	valid := DamageIntent{Origin: Origin{Key: k, SourceID: a.ID, TargetID: d.ID, SkillID: "dot-skill", EffectID: "dot", ParentEventID: "release"}, Channel: Physical, CoefficientBPS: 5000, Frozen: frozen}
	for _, life := range []struct {
		name                   string
		deadSource, deadTarget bool
	}{{"living", false, false}, {"source-ko", true, false}, {"target-ko", false, true}, {"both-ko", true, true}} {
		t.Run(life.name, func(t *testing.T) {
			source, target := a, d
			source.Attack = 1000
			if life.deadSource {
				source.HP = 0
			}
			if life.deadTarget {
				target.HP = 0
			}
			s := snapshot(t, SnapshotInput{Tick: 7, Fighters: []Fighter{source, target}})
			result := resolve(t, s, []DamageIntent{valid}, nil)
			if life.deadTarget {
				if len(result.Hits) != 0 || len(result.Targets) != 0 {
					t.Fatal("valid periodic effect revived/retargeted KO")
				}
			} else if len(result.Hits) != 1 || result.Hits[0].Unshielded != 50 || result.Hits[0].Attack != 100 {
				t.Fatal("periodic effect failed to preserve frozen offense")
			}
			for _, tc := range []struct {
				name   string
				mutate func(*DamageIntent)
			}{
				{"missing frozen", func(x *DamageIntent) { x.Frozen = nil }},
				{"zero final ordinal", func(x *DamageIntent) { x.Key.Path[0].PeriodOrdinal = 0 }},
				{"different channel", func(x *DamageIntent) { x.Channel = Arcane }},
				{"different coefficient", func(x *DamageIntent) { x.CoefficientBPS++ }},
				{"different application", func(x *DamageIntent) { x.Key.Root.Ordinal++ }},
				{"no parent provenance", func(x *DamageIntent) { x.ParentEventID = "" }},
			} {
				t.Run(tc.name, func(t *testing.T) {
					bad := valid
					tc.mutate(&bad)
					// A valid intent (different root) precedes the malformed one, to
					// verify that no partial batch can be returned even after a calculation.
					preceding := hit(source, target, 1, 7, 777)
					got, err := ResolveBatch(s, []DamageIntent{preceding, bad}, nil)
					if err == nil || !reflect.DeepEqual(got, Result{}) {
						t.Fatalf("invalid periodic provenance accepted or partial result: err=%v", err)
					}
				})
			}
		})
	}
}

func TestPeriodicHealRejectedButPeriodicAncestorAllowed(t *testing.T) {
	a, d, d2 := fighter(Attacker, 1), fighter(Defender, 1), fighter(Defender, 2)
	d.HP = 10
	orig := origin(d, d2, "heal", "heal", 7, 1)
	bad := HealIntent{Origin: orig, CoefficientBPS: 10}
	bad.Key.Path[0].PeriodOrdinal = 1
	for _, dead := range []bool{false, true} {
		target := d2
		if dead {
			target.HP = 0
		}
		s := snapshot(t, SnapshotInput{Tick: 8, Fighters: []Fighter{a, d, target}})
		if got, err := ResolveBatch(s, nil, []HealIntent{bad}); err == nil || !reflect.DeepEqual(got, Result{}) {
			t.Fatal("periodic heal accepted")
		}
	}
	// A heal produced by reaction to an earlier DoT is not itself a DoT.
	root := directKey(a, d, "dot-skill", "dot", 1, 1)
	root.Path[0].PeriodOrdinal = 1
	root.PathLen = 2
	root.Path[1] = ActionStep{Token: ActionToken{Kind: Binding, BindingID: "on-dot"}, EffectID: "heal", EmitterRole: Enemy, EmitterSlot: d.Slot.Number, TargetRole: Enemy, TargetSlot: d2.Slot.Number}
	good := HealIntent{Origin: Origin{Key: root, SourceID: d.ID, TargetID: d2.ID, SkillID: "heal", EffectID: "heal", Depth: 1, ParentEventID: "period-1"}, CoefficientBPS: 10}
	s := snapshot(t, SnapshotInput{Tick: 8, Fighters: []Fighter{a, d, d2}})
	if r := resolve(t, s, nil, []HealIntent{good}); len(r.Heals) != 1 || r.Heals[0].Amount != 10 {
		t.Fatal("ordinary reaction to periodic ancestor rejected")
	}
}

func TestBattleStartStatusOnly(t *testing.T) {
	a, d := fighter(Attacker, 1), fighter(Defender, 1)
	a.Attack = 100
	m := mod(d, d, "ward", "incoming-half", 5000, 50, 0, 1)
	m.Key.Root.Kind = BattleStart
	sh := guard(d, d, "opening-shield", 10, 50, 0, 10, 2)
	sh.Key.Root.Kind = BattleStart
	s := snapshot(t, SnapshotInput{Tick: 0, Fighters: []Fighter{a, d}, Groups: []Group{{"ward", Incoming, Replace, 1}}, Modifiers: []Modifier{m}, Shields: []Shield{sh}})
	r := resolve(t, s, []DamageIntent{hit(a, d, 10000, 0, 1)}, nil)
	if len(r.Hits) != 1 || r.Hits[0].Unshielded != 50 || r.Hits[0].Absorbed != 10 || r.Targets[0].AfterHP != 60 {
		t.Fatal("valid startup statuses did not apply to ordinary cast")
	}
	opening := hit(a, d, 10000, 0, 1)
	opening.Key.Root.Kind = BattleStart
	h := HealIntent{Origin: origin(d, d, "heal", "heal", 0, 2), CoefficientBPS: 100}
	h.Key.Root.Kind = BattleStart
	for _, tc := range []struct {
		name   string
		damage []DamageIntent
		heal   []HealIntent
	}{
		{"opening-damage", []DamageIntent{opening}, nil}, {"opening-heal", nil, []HealIntent{h}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := ResolveBatch(s, tc.damage, tc.heal); err == nil || !reflect.DeepEqual(got, Result{}) {
				t.Fatal("battle-start root entered HP calculation")
			}
		})
	}
	app := directKey(a, d, "dot-skill", "dot", 0, 5)
	app.Root.Kind = BattleStart
	if _, err := s.FreezeOffense(a.ID, d.ID, "dot-skill", "dot", app, Physical, 10000); err == nil {
		t.Fatal("battle-start periodic release accepted")
	}
	// The precombat root remains status-only at later ticks, not merely t=0.
	// The accepted descriptor graph cannot trigger HP reactions from any
	// battle-start status (reactive origins are damage/dot or basic only).
	later := snapshot(t, SnapshotInput{Tick: 8, Fighters: []Fighter{a, d}})
	opening.Depth = 1
	opening.ParentEventID = "startup-status"
	if _, err := ResolveBatch(later, []DamageIntent{opening}, nil); err == nil {
		t.Fatal("battle-start root produced later HP effect")
	}
}

func TestSelectedModifierViewIsAuthoritativeAndDetached(t *testing.T) {
	a, d := fighter(Attacker, 1), fighter(Defender, 1)
	in := SnapshotInput{Tick: 8, Fighters: []Fighter{a, d}, Groups: []Group{{"ward", Incoming, Replace, 1}}, Modifiers: []Modifier{
		mod(d, d, "ward", "strong", 5000, 80, 1, 1), mod(d, d, "ward", "weak", 8000, 20, 1, 2),
	}}
	s := snapshot(t, in)
	view := s.SelectedModifiers(d.ID, Incoming)
	if view.Len() != 1 || view.At(0).EffectID != "strong" {
		t.Fatal("view did not expose true selected winner")
	}
	v := view.At(0)
	v.FactorBPS = 0
	copy := view.Copy()
	copy[0].FactorBPS = 0
	if s.SelectedModifiers(d.ID, Incoming).At(0).FactorBPS != 5000 || s.SelectedModifiers(a.ID, Outgoing).Len() != 0 {
		t.Fatal("selection witness aliases caller")
	}
	h := resolve(t, s, []DamageIntent{hit(a, d, 100, 8, 1)}, nil).Hits[0]
	if h.Incoming.Len() != 1 || h.Incoming.At(0) != view.At(0) || h.Unshielded != 50 {
		t.Fatal("read view differs from actual resolver")
	}
}
