# Damage domain, battle.v3 (#139)

This is a pure calculation package, not a playable v3 ruleset. The server
adapter/authoring subsystem must resolve the versioned catalogue, targets and
eligible status applications **before** building a snapshot; it must not accept
these structures from the browser. No existing v2 route, receipt, golden
replay, catalogue, or skill code is changed.

API sequence:
1. At the tick boundary the lifecycle owner (#140) performs expiry, KO/dispel
   cleanup and activation. Supply post-cleanup eligible modifier and shield
   candidates to `NewSnapshot`. It validates and owns copies of its inputs,
   ranks refresh/stack winners and arbitrates old+new shields. The lifecycle
   owner retains `ActiveShield` and records `ReplacedShields`; queued effects
   whose start is in the future must not be passed.
2. Once per periodic effect release, optionally use `FreezeOffense`. Its
   opaque frozen source/stat, exact outgoing evidence, and authored
   channel/coefficient can be reused only
   for that application's scheduled occurrences. A positive final path period ordinal requires this frozen proof, even
   for an already fallen caster/target; a proof on a nonperiodic emission
   or a periodic heal is rejected. Earlier periodic ancestors are allowed
   for ordinary reaction emissions. The later target's armor,
   incoming modifier groups, and shield come from the current snapshot.
3. Declare all damage/heal intents with cast roots and semantic comparable ActionKeys, not
   traversal indexes. The battle-start root is status-only in v3 and cannot
   initiate HP effects or their descendants. `ResolveBatch` rejects duplicate keys/bad data and
   returns either the entire batch or an error with a zero result. The caller
   applies per-target HP once and consumes exactly the recorded shields. There
   is no mutable combat-world callback.
4. `DamageResolved` preserves source/target/skill, channel, selected
   mitigation and factor/application evidence, unshielded damage, shield
   consumption, pre-HP intent, and actual net-loss attribution. Thresholds,
   KO and reaction ownership/qualification rely on `TargetDelta` together
   with those records. Queue admission, reactions, source-death lifecycle,
   dispels, movement, energy, catalogue loading and wire replay are not part
   of this package (#140/#141/#131).

The common path uses checked/cross-cancelled uint64 fractions; a bounded
big.Int path covers adversarial 32-group × four-stack products. Exact stage
products are cached once per snapshot; the modifier witness is an immutable view (Len/At/Copy), not a mutable shared slice, with one downward rounding at the
final quotient; no float or fixed-point truncation. A hit is bounded at
160,000,000 and aggregate HP math uses checked int64. The distinct group
stage and count constrain the largest possible raw quotient numerator to
1,866 bits and denominator to 1,728 bits. A large ratio is reduced once
per stage, not once per modifier. Frozen ratios and normal snapshots do not
alias mutable scratch, input or output evidence.

Conformance tests read accepted contract JSON files rather than copying
expected numeric/batch results. The 17 batch fixtures run all 45 input
permutations; the fixture adapter pre-filters expiry, dead-source and dispel
cases, since actual lifecycle is #140. Three reaction input batches are
tested for damage/attribution only; admission, root consumption and budgets
are explicitly not implemented here. An independent big.Rat oracle compares
500 seeded valid arithmetic cases; another 100 seeded batches check HP/loss/absorption invariants and full permutation equality. Native and js/wasm test/benchmark
commands (from backend):

```sh
go test -race ./internal/battle/v3/damage
go test -run '^$' -bench . -benchmem ./internal/battle/v3/damage
GOOS=js GOARCH=wasm go test -exec "$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./internal/battle/v3/damage
```

Local measurements (Go 1.26.12, cloud AMD EPYC 9V45, Node 24.24.0
running actual js/wasm; not a physical phone or full v3 battle):

| workload, cached snapshot | native | js/wasm |
|---|---:|---:|
| 10 hits | 17.2 us | 56.5 us |
| 64 hits | 148.8 us | 315.4 us |
| 256 hits | 485.1 us | 1.49 ms |
| 2 coprime factors, cached hit | 100.7 ns | 111.9 ns |
| 128 near-unity factors, cached hit | 250.3 ns | 1.47 us |

These are short 100ms Go benchmark samples, not a mobile latency SLA.
Ordinary stage computation (0 or 2 factors) and the corresponding cached
hit report zero allocations; a 128-factor exact stage takes about 50.6us
in this WASM environment, cached for the tick. WASM batch allocations
are 16.4/99.1/365.9 KB per 10/64/256 hits respectively, including full
semantic impact keys and results. World integration and real mobile
profiling remain later tasks.
