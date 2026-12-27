// Package battle owns the authoritative, versioned clock of the battle simulation.
// It does not import network, storage, time, or platform-specific code.
package battle

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

const (
	RulesVersion        = "classic-tick-v1"
	TickMS              = 50
	LastTick     uint32 = 1800   // Start at t=0; finish after processing t=90 s, inclusive.
	MaxEvents           = 100000 // battle.v1 wire limit
	teamSize            = 5
)

type Side uint8

const (
	Attacker Side = iota
	Defender
)

// Refs identify the exact immutable inputs. Resolution belongs to the caller;
// substituting a freshly loaded catalog for an archived one is not permitted.
type Refs struct{ Rules, Catalog, Snapshot string }
type Request struct {
	Refs Refs
	Seed string
}
type Fighter struct {
	ID       string
	Side     Side
	Slot     uint8
	Priority int32
}
type Snapshot struct {
	Refs     Refs
	Fighters []Fighter
}
type Phase string

const (
	Status  Phase = "status"
	Declare Phase = "declare"
	Resolve Phase = "resolve"
	Defeats Phase = "defeats"
)

type Turn struct {
	Tick    uint32
	Phase   Phase
	Fighter Fighter
}

// World owns one run's combat state. Step consumes random values explicitly and
// emits zero or more events in local causal order. Return fresh value payloads
// without mutable aliases. Eliminated is checked only after all end-of-tick work.
type World[E any] interface {
	Step(Turn, *Random) []E
	Eliminated() bool
}

// Entry wraps a rules event for the internal ledger. It is not a public wire DTO.
type Entry[E any] struct {
	Seq   int    `json:"seq"`
	Tick  uint32 `json:"tick"`
	Event E      `json:"event"`
}
type Timeline[E any] struct {
	EndTick uint32     `json:"endTick"`
	Reason  string     `json:"reason"`
	Events  []Entry[E] `json:"events"`
}

var validID = regexp.MustCompile(`^[a-z][a-z0-9._-]{0,63}$`)

func turnOrder(fighters []Fighter) ([]Fighter, error) {
	if len(fighters) != teamSize*2 {
		return nil, errors.New("battle: expected two teams of five")
	}
	var slots [2][teamSize]bool
	// Ten fighters maximum; linear uniqueness checks avoid hash iteration entirely.
	for i, f := range fighters {
		if !validID.MatchString(f.ID) || f.Side > Defender || f.Slot < 1 || f.Slot > teamSize {
			return nil, fmt.Errorf("battle: invalid fighter at %d", i)
		}
		if slots[f.Side][f.Slot-1] {
			return nil, fmt.Errorf("battle: duplicate slot %d on side %d", f.Slot, f.Side)
		}
		slots[f.Side][f.Slot-1] = true
		for _, other := range fighters[:i] {
			if other.ID == f.ID {
				return nil, fmt.Errorf("battle: duplicate fighter ID %q", f.ID)
			}
		}
	}
	order := slices.Clone(fighters)
	slices.SortFunc(order, func(a, b Fighter) int {
		if priority := cmp.Compare(b.Priority, a.Priority); priority != 0 {
			return priority
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return order, nil
}

// Run executes one fresh world against a resolved private snapshot. The single
// stream and total visitation order are part of RulesVersion, not runtime options.
func Run[E any](in Request, s Snapshot, w World[E]) (Timeline[E], error) {
	return runVersion(RulesVersion, in, s, w)
}

func runVersion[E any](version string, in Request, s Snapshot, w World[E]) (Timeline[E], error) {
	var empty Timeline[E]
	if w == nil {
		return empty, errors.New("battle: missing world")
	}
	if in.Refs.Rules != version || in.Refs != s.Refs || !validID.MatchString(s.Refs.Catalog) || !validID.MatchString(s.Refs.Snapshot) {
		return empty, errors.New("battle: unresolved or unsupported immutable inputs")
	}
	rng, err := parseSeed(in.Seed)
	if err != nil {
		return empty, err
	}
	order, err := turnOrder(s.Fighters)
	if err != nil {
		return empty, err
	}
	result := Timeline[E]{Events: []Entry[E]{}, Reason: "time_limit", EndTick: LastTick}
	for tick := uint32(0); tick <= LastTick; tick++ {
		for _, phase := range [...]Phase{Status, Declare, Resolve, Defeats} {
			for _, fighter := range order {
				events := w.Step(Turn{Tick: tick, Phase: phase, Fighter: fighter}, &rng)
				if len(events) > MaxEvents-len(result.Events) {
					return empty, errors.New("battle: replay event limit exceeded")
				}
				for _, e := range events {
					result.Events = append(result.Events, Entry[E]{Seq: len(result.Events), Tick: tick, Event: e})
				}
			}
		}
		if w.Eliminated() {
			result.EndTick = tick
			result.Reason = "elimination"
			return result, nil
		}
	}
	return result, nil
}
