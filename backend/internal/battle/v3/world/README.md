# Authoritative v3 combat world (#157 / 04-24)

The pure `world.State.Step` integrates accepted #139 damage and #140
effect lifecycle. `world.Simulate` is a cancellable offline convenience
wrapper around the same incremental step API. There is no HTTP, database,
profile, award/purchase, frontend, AI model call, or manual command mode.
The #141 adapter owns versioned wire replay, server routes, and WASM
packaging; #142 owns the reviewed enhanced kit data and enable gate.

## Trusted content and signature bridge

`battle/v3/roster.Load` verifies the three existing canonical source files
(roster.v1, shoal.v1, wave2.v1) using the same digest-bound trialcatalog
loaders, extracting schools from those exact bytes. `Resolve` accepts
canonical ID/slot selections only, and obtains L1 base stats and original
signature IDs, roles, timing and coefficients. It does not change the
old loaders or v2 replay. `world.New` validates ten actors/five distinct
hero IDs and slots per side, fixed full HP/empty energy, valid role, stats,
signature operation/selector and secondary schedule. Seed is the same
16-character lower-case hex private input as v2; no draws exist yet.

The versioned `classic-baseline-v1` bridge preserves native target classes
including wounded-ally full-health fallback, minimal HP ratio, ready-ally
highest nonfull energy excluding self, front/rear row, lane preferences,
and the originally allowed front/rear fallbacks. Ties use relative
formation slot, not attacker/defender ID prefixes. At declaration, lock
targets; on release filter that exact list, never reselect. Legacy
signature effects have their original skill ID and a distinct legacy
effect ID. Guard is server Attack×Bps, floor, min1 as before, rejected
rather than clamped if beyond the accepted shield bound. The sole existing
plumb-mark control overlay is an explicit versioned signature-ID table,
not a hero branch. Guard/control preserve old nominal durations (100/20
ticks) and persist independently of source unless the target falls; v3
status activation is next-tick, not v2 same-tick mitigation.

Only exact equivalent authored row damage/heal definitions can replace the
baseline direct emission. Their effect ID can differ from the old **skill**
ID, but their operation, physical/arcane channel, selector and coefficient
must match. Any ambiguous primary is rejected, never dispatched twice.
`Roster.BaselineCatalog` builds real compatible row abilities from pinned
data (not dummy effects) for diagnostic baseline tests. Real #142 enhanced
abilities must use its separately reviewed catalogue and versioned server
secondary schedule; neither that private asset nor product enable is
included in this PR.

## Virtual tick and causal order

1. Effect lifecycle boundary: expiration, KO cleanup, common dispel,
   eligible activation/selection and due reactions; capped intrinsic
   regeneration. Read one immutable actor/energy/status/occupied-position
   snapshot. Signature-start eligibility reads control and capped energy.
2. One actor pending action at a time. Ready valid signature first, then
   ready configured secondary (cost0), then basic or movement. No-target
   attempts do not spend energy, cooldown or recovery. Accepted signature
   cooldown starts at declaration (80 ticks); secondary uses its configured
   first-ready/windup/recovery/cooldown, with validity from authored binding
   targets. Already released/declared actions are not canceled by new
   control or energy drain. The opaque `SkillTargetPlan` captures
   all per-binding authored targets at declaration and is registered in
   that exact frame. Release must present the same accepted plan, not one
   originating in a different battle or divergent branch. The lifecycle
   keeps at most one pending plan per actor, pruned at release, KO or end;
   missing valid due releases are errors. The compiled catalogue is
   detached from its caller at battle construction.
3. Compute every movement proposal against the **same** occupied snapshot
   on the 13×7 field, bounded BFS, mirrored horizontal neighbors. No move
   enters an initially occupied cell. Resolve contested free cells separately
   by immutable relative slot then hero ID; exact ties wait, not attacker
   prefix. Both cast declaration and pending-basic range check read the
   original start-of-tick positions, not another actor's sequential move;
   movement becomes visible at the next tick. Basic windup=max(1,interval/4),
   recovery=interval-windup, movement interval4 ticks. Legacy signatures
   and authored effects use their pinned formation/selectors, not basic
   reach. Source/target KO or invalid basic range cancels its locked
   release. Partial surviving row targets may release; lost targets are
   explicit. Cost paid at declaration is never refunded.
4. Due actions become typed direct proposals or data-driven binding
   releases in the accepted lifecycle. One authoritative damage/HP batch;
   no actor pointer changes HP/energy during traversal. Per-skill ordinal
   assigned at declaration by the actor. ActionEvent release root has
   actual release tick; cast/cancel events retain planned due tick and
   original ordinal/target IDs. KO and terminal cancel all outstanding
   casts, including a planned release after the time limit.
5. Apply exactly one new world state. No gameplay decisions depend on
   incoming loadout iteration or replay presentation. Stop after
   elimination or processing tick1800 inclusive; outcome/reason match
   v2 conventions (both surviving at timeout = draw). A failed/canceled
   simulation returns no partial result. Real competitive fairness is
   still #131; exact symmetric movement contenders may wait; no win-rate
   balance or competitive mirror proof is claimed.

## One energy authority (v3)

`effects.State` owns energy. `world` has no extra mutable energy field.
Boundary (living actor at t>0 and t%20=0) +7 capped at100, before
declaration. Signature start only from100, cost100 exactly once (explicit
typed declaration operation, not hostile drain); a lost/invalid due target
does not refund. E96 or E97→100→cost0, no overflow retained.
Resolution aggregates authored signed energy, +10 for each valid landed
basic (even if shielded/immune or the source is simultaneously KO), and +4
once per surviving target whose final HP is below tick-start HP. Invalid
target/range, already dead actor, complete absorption/heal-cancelled net
loss, and KO target do not earn unwarranted +4. The signed settlement sum
clamps once to [0,100]. Intrinsic contribution proof and boundary,
declaration and settlement EnergyDelta stages are separate from effect
origins for replay. No intrinsic gain from a reaction/secondary merely
because its effect hits.

## Verified local scenarios and limits

- All 20 exact school/base stats/signatures verified against real source
  bytes; known invalid digest rejected. Twelve old legacy target class
  witnesses, occupied snapshot conflict, locked target lost range, target
  plan KO/foreign provenance, ready signature priority, actual secondary
  release, control from plumb-mark preserving already paid due guard,
  no-target no cost/cooldown, terminal timeout cancellation.
- Actual original-starter ordered 5×5 baseline: 542 ticks, 25 movement
  events, 161 releases, 24 primary signatures, 12 authored read-equivalent
  row activations, 6 scaled guards, 1 old plumb-mark control. Reordered
  loadouts produce the complete identical result; test reconstructs final
  HP, energy, position, checks all cast/release/cancel pairs and compares a
  stable internal baseline JSON fingerprint bacec668ba72c663c09f8947ddc6dcd424ff9c842875db77403a2ab00f5cb1bd across native and Go WASM
  (this is **not** the #141 public replay wire format).
- Real intrinsic phase tests include capped E96/E97 regeneration, duplicate
  cost, simultaneously signed authored contributions, fully shielded basic,
  surviving net loss vs heal and mutual action on source KO.
- #142 private draft is not installed by #157. Separate temporary real
  integration probe found the expected opening trace on both legal
  lineups and all five A/B variants at t6, all four secondary effects and
  actual periodic damage; #142 must rerun and validate its reviewed data
  against the accepted engine before enabling production.

Run from backend:
```sh
go test -race -cover ./internal/battle/v3/...
GOOS=js GOARCH=wasm go test -exec "$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./internal/battle/v3/...
go test -run '^$' -bench BenchmarkBaselineWorld -benchtime=1x -benchmem ./internal/battle/v3/roster
```

One-shot benchmark on cloud AMD EPYC 9V45 (Go1.26.12), actual complete
542-tick baseline simulation plus retained result: native 19.63 ms,
12,864,896 aggregate allocated bytes; actual Go WASM under Node 24,
62.26 ms, 12,843,480 aggregate allocated bytes. These are single-host
samples, not live RSS, mobile measurements, rendering or UI throughput.
