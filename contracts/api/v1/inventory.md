# Earned inventory · equipment.v1

All responses are private/no-store. Supply the guest cookie; the optional read and mandatory write X-Expected-Profile UUID are preconditions, never identity selectors. Every POST requires same origin, application/json and a unique Idempotency-Key. A retry of the identical request returns the byte-identical original snapshot. A reused key with a different normalized command conflicts. Only authenticated campaign first victories (including historical backfill) grant equipment; there is no mint endpoint.

| Endpoint | JSON |
|---|---|
| GET /api/v1/profile/equipment | No body. Snapshot with equipmentVersion, heroes, items and starterCopyChoice. |
| POST /api/v1/profile/equipment/equip | {heroId,slot,instanceId,expectedRevision}. Pass null to unequip. Revision comes from that hero. Replacement returns the old item to inventory; an item worn by someone else must first be explicitly removed. |
| POST /api/v1/profile/equipment/ascend | {heroId,quote}. Exact quote from heroes[].next; preview includes copiesRequired, remainingCopies if sufficient, minimum level, resulting rank and openedSlots. No client-authoritative costs. |
| POST /api/v1/profile/equipment/starter-copy | {heroId}. Consume the single stage-1-6 choose-one entitlement on an owned starter. Same choice never grants a second copy, different choice after use conflicts. |

Snapshot heroes list includes level, copies, rank, revision and equipped slots. Item instances include instanceId, definitionId, definitionVersion and sourceNode; equippedBy is absent if in the bag. New heroes and bags start at revision zero. Each actual change to a hero's loadout or rank increments that hero's revision. No-op equip/unequip does not. On 412 stale_inventory re-read and ask the player to reconfirm instead of automatically replaying a new purchase. Response after an old successful retry describes the original command, not current live state; GET fetches current state.

### Pending command continuity

Persist the original owner UUID, route, typed intent (including its revision or quote), and idempotency key before dispatch. On a network failure, 401 unauthenticated, or 409 profile_changed, hide the stale owner's private UI and stop dispatch under the new cookie, but **retain** the original owner's pending entry: its command may have committed before the failure. Never translate that entry to another owner's UUID, use it under the new profile, or make a fresh key for the same uncertain command. Restore the original profile deliberately and retry the exact original attempt only after that profile is confirmed active. Compare-and-delete only the matching journal entry after a terminal response for that exact owner, key, route and intent; a delayed response must not erase a newer attempt. A definitive 412 stale_inventory after an authenticated retry means re-read state and obtain a new user confirmation before creating a new intent/key. A successful old receipt is not a current projection and must never overwrite a later snapshot.

404 resource_not_owned; 409 item_in_use, recipe_unavailable, choice_unavailable, idempotency_conflict; 422 incompatible_item. None of these apply a partial mutation.
