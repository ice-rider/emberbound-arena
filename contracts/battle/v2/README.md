# BattleResult v2 · classic-skills-v2

This is a **public event replay**, not an executable input, an entitlement, a damage formula or an API request. It contains neither seed, internal loadouts, RNG draws nor a reward grant. [Schema](battle-result.schema.json) is closed; unknown keys/kinds are errors. v1 and its reader remain unchanged. Ten original fighters, 50 ms/tick, inclusive time limit 1800. Apply flat events in seq order, including events sharing a tick; replay at any speed without recomputing combat. End by elimination (last side or simultaneous draw) or timeout (draw). A thrown simulated attack may resolve on its caster's last tick before defeat.

## Rendering

Initialize from ten initialFighters: stats shown to the player plus initial integer position, not equipment or private stats. Grid is 13×7: (0,0) upper attacker-side corner, x grows toward defender, y increases downwards; mirror/scale solely for display. Slots are **immutable tactical assignments**, not current grid cells. Event fields in addition to kind/seq/tick:

| Kind | Fields | Meaning |
|---|---|---|
| move | actor, from, to | Single adjacent-cell move. Visual tween to destination; never choose new destinations on the client. |
| cast | actor, skill, targets[], windupTicks, recoveryTicks | Locked visual intent. For a basic skill the ID is `basic`; signature IDs come from roster.v1. Effects are never inferred from this event. |
| damage / heal | actor, target, skill, amount | Effective positive **net** HP change only, after simultaneous damage and healing cancel and bounds apply. Zero net emits neither delta. |
| energy | target, value | Absolute post-operation resource, including zero on spend. |
| defeat | target | Once, after all due impact resolutions for tick; no revival. |
| effect_applied | actor, target, skill, effect, amount, untilTick | New marker. shield amount is a single-hit absorption cap; control amount=1. Expiry is **exclusive**. |
| effect_ended | actor, target, skill, effect, reason | Matching source and skill. Reasons: expired, depleted, replaced, defeated, battle_end. Never silently drop a marker. |
| shield_absorb | actor, target, skill, amount, remaining | Incoming attack and amount absorbed; remaining=0 because guard is single-hit. Immediately followed by shield end. |

One shield and one control maximum per recipient. Replacement ends the previous marker before starting the new one. On knockout or terminal battle frame any remaining markers get explicit ends. Client displays events, not guesses about status lifetimes.

## Versioned rule overlay

Energy starts at 0, cap/cost 100. Gain +7 every 20 ticks after tick zero, +10 on landing a basic, +4 once per tick for a surviving target whose accumulated HP actually decreases (not per attributed event and not when shield/counter-healing negates loss). Full resource, available named target, expired cooldown and no pending action/control permit a signature. Spend once at declaration, lock targets through windup, no retarget/refund when target disappears. Cooldown is 80 ticks from declaration; movement/basic may resume after windup+recovery. Skill power, targets, timing and side relationship are catalog-driven. Damage uses armor for physical, resistance for arcane. No heal can target zero HP. Guard lasts at most 100 ticks, next positive hit consumes it completely, unused capacity included. Hit absorbed in full emits no zero-HP damage event.

Explicit overlay on the original **plumb-mark** signature only: its -25 energy drain is followed by 20 ticks during which the target cannot **start a new signature**. Does not stop basic movement, attacks, or cancel an already declared action. Refresh ends the prior marker and starts a fresh window. This is a rule of classic-skills-v2 and does not modify frozen roster.v1. There is no global stun and no hidden resource gain.

During Resolve all due actions retain start-of-resolution living target eligibility. Due status applications happen before HP impact accumulation, single-hit shield absorption follows deterministic intent order, and effective damage/heal are summed per target. Final HP is clamp(startHP + totalHeal − unabsorbedDamage, 0, maxHP). Only the net effective delta is projected to the client, attributed in stable intent order among sources of its sign; zero net produces no damage/heal event. Cast and shield events are retained even when HP changes cancel. No target can momentarily reach zero and be healed back; an entity killed last tick is excluded. On the final phase, all HP projections complete before any defeat, including outgoing hits due on the same tick from an actor whose HP reaches zero.

## Tests

`go test ./internal/battle` (backend) serializes the real sluice-echo baseline match to compare with the exact [shared fixture](examples/result.json). All stats and skills come from the original roster.v1. This file is test-only; the server computes each guest battle, the browser never substitutes this fixture. Python checks closed JSON Schema and replay semantics; TypeScript independently consumes the same fixture:

```sh
python3 -m pip install -r ../v1/requirements-test.txt
python3 -m unittest -v test_contract.py
python3 validate.py examples/result.json
node --experimental-strip-types --test replay.test.ts
```

