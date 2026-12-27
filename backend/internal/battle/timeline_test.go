package battle

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
)

// A scripted ruleset deliberately exercises the scheduler, not damage or target selection.
type recorder struct {
	tick       uint32
	done       uint32
	emitEvents bool
	lastPhase  Phase
	seen       int
	flood      bool
}

func (r *recorder) Step(t Turn, rng *Random) []string {
	r.tick = t.Tick
	r.lastPhase = t.Phase
	r.seen++
	if r.flood {
		return make([]string, MaxEvents+1)
	}
	if !r.emitEvents || (t.Fighter.ID != "a" && t.Fighter.ID != "b" && t.Fighter.ID != "z") {
		return nil
	}
	if t.Tick == 0 && t.Phase == Declare || t.Tick == 1 && t.Phase == Resolve {
		return []string{fmt.Sprintf("%s:%s:%016x", t.Phase, t.Fighter.ID, rng.Next())}
	}
	return nil
}
func (r *recorder) Eliminated() bool { return r.tick == r.done }
func setup() (Request, Snapshot) {
	refs := Refs{Rules: RulesVersion, Catalog: "roster.v1", Snapshot: "snapshot-1"}
	s := Snapshot{Refs: refs}
	for i, id := range []string{"z", "i", "h", "g", "f", "b", "a", "e", "d", "c"} {
		side := Attacker
		if i >= 5 {
			side = Defender
		}
		f := Fighter{ID: id, Slot: uint8(i%5 + 1), Side: side}
		if id == "z" {
			f.Priority = 1
		}
		s.Fighters = append(s.Fighters, f)
	}
	return Request{Refs: refs, Seed: "0000000000000000"}, s
}
func TestGoldenReplayFromPermutedSnapshots(t *testing.T) {
	want, err := os.ReadFile("testdata/timing-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	in, s := setup()
	for run := range 120 {
		// Deterministic permutations of both sides, preserving immutable IDs/slots.
		first := 0
		if run >= 100 {
			first = run % 10
		}
		rotated := append(slices.Clone(s.Fighters[first:]), s.Fighters[:first]...)
		if run >= 110 {
			slices.Reverse(rotated)
		}
		s2 := s
		s2.Fighters = rotated
		original := slices.Clone(rotated)
		w := &recorder{emitEvents: true, done: 1}
		out, err := Run(in, s2, w)
		if err != nil {
			t.Fatal(err)
		}
		got, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, bytes.TrimSpace(want)) {
			t.Fatalf("run %d\n%s\nwant %s", run, got, want)
		}
		if !slices.Equal(s2.Fighters, original) {
			t.Fatal("engine reordered caller's snapshot")
		}
		if w.seen != 80 || w.lastPhase != Defeats {
			t.Fatalf("stopped mid-tick: %+v", w)
		}
	}
}
func TestTimeoutDoesNotProcessAnotherTick(t *testing.T) {
	in, s := setup()
	w := &recorder{done: LastTick + 1}
	out, err := Run(in, s, w)
	if err != nil {
		t.Fatal(err)
	}
	if out.Reason != "time_limit" || out.EndTick != LastTick || w.tick != LastTick || w.seen != (int(LastTick)+1)*40 {
		t.Fatalf("timeout: %+v; steps %d", out, w.seen)
	}
	w = &recorder{done: LastTick}
	out, err = Run(in, s, w)
	if err != nil || out.Reason != "elimination" || out.EndTick != LastTick {
		t.Fatalf("elimination at deadline: %+v %v", out, err)
	}
}
func TestInvalidInputsCannotProduceReplay(t *testing.T) {
	bad := []func(*Request, *Snapshot){
		func(r *Request, _ *Snapshot) { r.Seed = "000000000000000G" },
		func(r *Request, _ *Snapshot) { r.Seed = "000000000000000A" },
		func(r *Request, _ *Snapshot) { r.Seed = "0" },
		func(r *Request, s *Snapshot) { r.Refs.Rules = "future"; s.Refs.Rules = "future" },
		func(r *Request, _ *Snapshot) { r.Refs.Catalog = "other" },
		func(r *Request, _ *Snapshot) { r.Refs.Snapshot = "other" },
		func(r *Request, s *Snapshot) { r.Refs.Catalog = ""; s.Refs.Catalog = "" },
		func(_ *Request, s *Snapshot) { s.Fighters = s.Fighters[:9] },
		func(_ *Request, s *Snapshot) { s.Fighters[0].ID = s.Fighters[5].ID },
		func(_ *Request, s *Snapshot) { s.Fighters[1].Slot = 1 },
		func(_ *Request, s *Snapshot) { s.Fighters[1].Side = 9 },
		func(_ *Request, s *Snapshot) { s.Fighters[1].Slot = 6 },
		func(_ *Request, s *Snapshot) { s.Fighters[1].ID = "Not-normalized" },
	}
	for n, mutate := range bad {
		in, s := setup()
		mutate(&in, &s)
		w := &recorder{}
		if _, err := Run(in, s, w); err == nil || w.seen != 0 {
			t.Errorf("case %d: invalid snapshot used", n)
		}
	}
	in, s := setup()
	if out, err := Run(in, s, &recorder{flood: true}); err == nil || len(out.Events) != 0 {
		t.Fatal("oversized replay escaped")
	}
}
func TestSeedAllBitsIncludingLeadingZeroes(t *testing.T) {
	for _, c := range []struct {
		seed string
		want uint64
	}{{"0000000000000000", 0xe220a8397b1dcdaf}, {"ffffffffffffffff", 0xe4d971771b652c20}, {"0123456789abcdef", 0x157a3807a48faa9d}} {
		r, err := parseSeed(c.seed)
		if err != nil {
			t.Fatal(err)
		}
		if n := r.Next(); n != c.want {
			t.Errorf("%s: %016x != %016x", c.seed, n, c.want)
		}
	}
}
