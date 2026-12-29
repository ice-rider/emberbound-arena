# Classic effects v3 public replay

This contract is the authoritative presentation output of the isolated
training endpoint. Authoring remains in effect-catalog.schema.json. Older
battle.v1 / battle.v2 recording readers are separate and old receipt bytes
must not be reserialized or forwarded through this decoder.

The initial fighter rows are server-owned L1 statistics. Catalog snapshot
records the three original digest-pinned roster files, enhanced effect file,
kit manifest, and world/adapter versions. Only the ten approved starters may
appear in this first v3 slice. New catalog versions need their own validated
decoder/version references.

Events are sparse rows ordered by tick and seq; data is a closed tagged
payload. A semantic originId of an application or impact differs from a row
index. Root IDs bind casts/reactions/periodic descendants; parentOriginId
and frozenOriginId identify earlier recorded causes. Battle-start status
roots have no cast row. Cast IDs identify one actor/skill/ordinal across
declaration, release (surviving and lost targets), or cancellation. On
terminal/KO outstanding casts are explicitly cancelled.

Read tick phases as boundary status/regen, moves and declarations,
declaration energy cost, releases, damage/heal proofs, settled HP,
settlement energy, terminal/KO and effect lifecycle. Movement arbitration is
simultaneous; don't reconstruct release eligibility from the displayed
post-move cells. Damage proof exposes attack, coefficient, actual armor or
resistance, exact selected outgoing/incoming modifier evidence, unshielded
damage, chosen shield/absorption, HP intent, and actual net-loss attribution.
One final downward rounding occurs in the server, not per displayed stage.
Do not subtract a hit or heal from displayed HP: only hp-settled changes HP.
Likewise apply only energy-settled; the three stages preserve capped
pre-tick regeneration, paid accepted signature cost, and signed settlement.

Run actual native/WASM comparison and the independent PostgreSQL isolation
gate from Product CI. validate_replay.py validates presentation invariants
and settled resource progression, not battle mechanics or competitive
fairness. Actual browser controls/renderer integration belongs to #143.
No manual or reward-bearing mode is implemented here.
