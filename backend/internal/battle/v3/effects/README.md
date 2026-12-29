# Battle v3: deterministic effects lifecycle (#140)

This package advances one virtual 50 ms tick at a time on the accepted
battle.v3 contract and pure #139 damage resolver. It is not a playable
v3 endpoint: no movement, networking, persistence, purchases, client
coefficients, automatic skill selection, or hero-specific switches exist
here. v2 and the accepted #139 solver are unchanged.

## Entry point for the server engine (#141 and future commands)

* Load a version-pinned catalogue with `LoadCatalog(raw, rosterSchools)`
  from the authoritative roster. Closed JSON fields, bounds, duplicates,
  selectors, references, *all* dependency edges including DoT, and longest
  reaction path are validated. No executable catalogue data.
* `NewState` accepts trusted resolved actors, including their energy and
  server stats. Real formation/team authorization and roster assembly belong
  to the engine adapter. It collects battle-start **status only** from one
  initial state.
* `State.BeginTick()` builds a read-only `Frame`. Boundary order: old
  expiry/KO cleanup, choose due reaction targets from one living view,
  common dispel against old candidates, freeze due reactive DoT using the
  post-dispel old view, active+new arbitration, current damage snapshot.
  A reactive shield admitted at tick t is visible in the snapshot at t+1;
  ordinary status emitted during t also waits until that boundary.
* `Frame.Actors()`, `Frame.ActiveStatuses()` and
  `Frame.SignatureBlocked(id)` are detached views. ActiveStatuses returns
  actual selected statuses only; EligibleStatuses includes waiting
  modifiers with explicit Selected flags. #139 exposes read-only selected
  modifier evidence; lifecycle never duplicates its arbitration. The engine checks
  signature-start control when admitting a **new** cast; an already released
  signature is unaffected. These APIs allow deterministic per-tick commands
  without requiring a precomputed battle. No manual-mode code yet.
* `Frame.Resolve(Declarations)` combines validated authored skill releases,
  already-authorized resolved direct actions, due periodic hits and reactive
  instant actions on the same snapshot. HP and energy are each clamped once.
  Status/dispel proposals from normal release are queued for the next
  boundary. It returns a new immutable state and the whole result, or
  neither if any validation/causal-budget check fails. The previous state can
  be safely used to retry or compare a command. Engine applies exactly one
  chosen state and discards the **entire** battle if a tick fails.
* `DirectAction` is the narrow trusted bridge for basic/retained legacy
  skills; the versioned #141/#142 adapter resolves legacy selectors and
  server-calculated guard strength in advance, with fixed signature ID,
  per-owner/skill release ordinal and selected target. The solver never
  clamps invalid >1M guard strength silently. Only damage/heal/shield/control/
  energy are allowed from this direct bridge. New authored modify/DoT/dispel
  must use validated data bindings. Direct IDs are separate from authored
  effect IDs; `basic` is reserved as both skill and effect ID (neither may alias
  the other), with explicit physical 10000bps meaning. The accepted
  listener contract listens to known authored damage/dot IDs or basic,
  not arbitrary unregistered legacy origins. Any broader legacy-origin
  subscription needs an explicit versioned adapter/catalogue contract,
  not an implicit alias to basic.
* `TickResult` includes status changes (with full application origin),
  damage/heal proof and actual loss, energy contributor origins, scheduled
  and applied dispel origins, admitted and executed/cancelled reaction
  lineage. `EventID(ActionKey)` is a deterministic internal reference;
  #141 owns the eventual versioned wire replay, canonical event sequences
  and presentation. State termination clears all status/queue data, records
  cancellation without refunding prior admission, and cannot be advanced.
  Future dispels discarded on terminal are explicitly reported as
  CancelledDispels, not pending ScheduledDispels.

## Semantics and bounded work

Selectors filter school before choosing. Slots are side-relative; wounded
selection uses exact HP/maxHP cross multiplication and no full-health or dead
locked-target fallback. Modifiers refresh by source/effect pair; waiting
stack candidates remain eligible and can promote at their original expiry.
Waiting/suppressed/promoted events distinguish modifier state transitions
from normal application without changing the original start/end.
Shield selection and one-hit consumption use #139; control uses one winner
by priority/end/effect/relationship/slot. Neither shield nor control losers
return. Every status interval is [start,end); periodic ticks are
start+period, start+2*period, ... strictly less than end. Persistent DoT
holds #139's exact frozen offense even after source KO. The frozen proof
owner is internal and no pointer is exposed in public status snapshots or
status event copies. Pending remove-on-KO
effects cannot appear after their source dies; dispel removes old eligible
and waiting status, not newly proposed status at the same boundary.

A reaction is admitted only after settled net HP. It uses the precise
originEffectId, recipient/source ownership rule, unshielded/actual-loss
distinction, single attributed crossing/KO, and living post-HP owner.
Same-tick candidates for one (root, owner, binding) choose greatest actual
loss including zero then full ImpactRank. The due queue is separately ordered by effect
priority, binding, relative owner slot and complete root-relative ActionKey
(not the immediate impact skill/effect prefix). All admitted records are marked
consumed before next tick, even if due selector has no target. Immutable
64-way copy-on-write consumption history limits copying to touched shards;
keys retain exact identity (hashing only chooses storage). Budget admission
is atomic, inclusive 256 new entries per tick and 16384 per battle. No
recursive runtime dispatch. Structural sharing of unchanged statuses and
preallocated snapshots avoids rebuilding the whole lifecycle on every tick.

## Verification

Tests load accepted catalogue and all 10 negative mutations plus malformed
JSON. The six accepted reaction competitions and five budget fixtures are
read directly; fixture reaction inputs are real #139 Go batches. Actual
virtual timelines cover simultaneous aura protection/KO, next-boundary
removal and response shield, waiting stack promotion, frozen persistent and
remove-on-KO DoT/dispel, reactive freeze after dispel before new activation,
control/start vs released cast, simultaneous energy, threshold/KO/no
retarget, terminal cleanup, immutable branching and matching input
permutation/reflection. A full actual 257-admission tick fails atomically
and the exact 256 tick succeeds.

Single synthetic stress sample from Go 1.26.12 on cloud AMD EPYC; actual
Go js/wasm under Node, **not a physical mobile or full-engine SLA**.
Ten actors, 50 all-ally aura candidates, 10 basic hits every fourth tick,
reactive shields and 1801 ticks including t=0 and t=1800:

| Build | Native elapsed | Native total allocated | WASM elapsed | WASM total allocated |
|---|---:|---:|---:|---:|
| First implementation | 1.002 s | 1,946,923,480 B | 2.836 s | 1,945,634,144 B |
| Structural sharing/ledger | 0.551 s | 735,841,424 B | 1.532 s | 734,526,696 B |

These are aggregate bytes allocated across the whole stress run, not peak
live memory; ~62% less allocation, one-shot measurements subject to host
noise. Remaining snapshot cost and real device frame/GC profile are explicitly
future integration/QA work, not proof of phone performance.

From backend:
```sh
go test -race -cover ./internal/battle/v3/effects
go test -run '^$' -bench BenchmarkVirtualTimeline -benchtime=1x -benchmem ./internal/battle/v3/effects
GOOS=js GOARCH=wasm go test -exec "$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./internal/battle/v3/effects
```
