# Classic v3 first enhanced starter slice · starter-kits.v1

Canonical server-authored data. **Only the original ten starter IDs** are allowed by this training slice; this is not a hero entitlement or campaign grant. The other roster IDs and established v2 modes/receipts are unchanged. HTTP/WASM transport and visual integration are separate from this loader.

- `effects.json`: accepted effects.v1 schema; 11 true effects/bindings (2 exact authored legacy row primaries plus 9 enhanced effects on 4 heroes). No hidden per-hero override.
- `kits.json`: closed versioned presentation/schedule contract, original signature IDs, allowed IDs and effect digest. Its raw bytes and the effect bytes are independently SHA-256 pinned by Go package `backend/internal/battle/v3/kits`. `kits.Load` accepts only this pair and an already validated canonical roster. `Effects`, `Secondaries`, `Version`, `Digests`, `Manifest`, `AllowedIDs`, `HasHero` serve the trusted adapter. Map/slice metadata is detached. Clients cannot supply a kit or coefficients.
- `acceptance.json`: tests only, never a product alternate configuration. All cases below are ten-unit 5×5.

## Skills and windows

Existing base stats, names, primary ID, timings, resources and target semantics derive from frozen roster.v1. Actual Tovrin spillway and Saeli double-weft match the accepted row descriptors and use exactly one authored primary each, not a simultaneous direct action. Other eight starter primary skills preserve legacy targeting/guard semantics through the versioned world adapter. No fabricated passives for those six without enhancement.

| Hero / original signature | Secondary: first/CD/windup/recovery (ticks) | Passive / counter |
|---|---|---|
| Орра / kiln-brace | Звон заслонки 80/160/7/10; front enemy signature-start control 18t | Свод печи: all living allies at t0, incoming x0.5 [0,32); expire/dispel or remove with source KO |
| Ивен / return-note | Мост созвучий 95/140/8/8; heal 4500bps own front | Тихая струна: self incoming x0.5 [0,24) + single-use 10 shield in same passive. Independent team/personal groups multiply. Wait or consume/dispel shield |
| Вей / kite-line | Срез натяжения 90/140/4/6; dispel old dispellable enemy front shields at following boundary | Петля возврата: actual HP loss from basic only; named attacker outgoing x0.8 for 30t. Fully shielded/healed or nonbasic does not trigger; refresh not stack |
| Нэме / afterglass | Угли послесвета 70/125/10/8; arcane DoT 3000bps, +12,+24,+36, end exclusive37, frozen outgoing | Закалённая рама: own DoT KO while alive → self outgoing x1.12 for 40t; dispel or survive/KO caster; persistent DoT cannot initiate posthumous boost |

Every secondary costs no energy and uses independent readiness; primary retains priority, accepted declaration consumes cooldown, no lost-target retarget. Passive labels map by binding ID on authoritative event lineage, not by changing event IDs. Artwork can reuse the original signature cues with distinct status outlines, text, timers, and one-use shield removal; no new visual assets in this task.

## Verification criterion and nonclaims

Python `python3 -m unittest -v test_kits.py` checks the closed manifest schema, exact digest and original IDs, bound references, two baseline rows and four kits, ten unique heroes in every acceptance formation, and all five A/B alternate catalogues (tests only). Go `go test -v ./internal/battle/v3/kits` from backend loads the exact product bytes and runs the real authoritative world independently from HTTP. Ten real trials: two legal lineups, five variants each. Same actual tick6 Kirsa→Iven lineage: 16−10→6, 32−10→22 without team, 32−10→22 without personal, 16 without shield, 65 without all. Reference design number after armor100: 15/40/40/25/100. Two additional fully canonical diagnostic matches require actual causal DoT KO/empowered hit and actual dispel of an existing enemy shield. Full replay order permutation equality, source/effect proof, actual HP delta, four secondary releases, scope/lifetime and non-leakage are checked. The fixture seed is fixed and starter loadouts are canonical level-one stats with no equipment.

These are selected conformance battles, not a fairness/balance audit, win-rate sample, physical-device benchmark or player-facing API result. #131 remains a separate competitive gate. Product CI additionally runs all existing v2 compatibility tests; no old roster, v2 contract, receipts or workflow gates changed.
