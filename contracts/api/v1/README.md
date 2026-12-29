# Guest battle API

`POST /api/v1/battles/simulate` accepts [a formation and encounter](examples/simulate-request.json) as JSON. No login, persistent rewards, campaign writes, public seed parameter or private account data. All ten roster heroes are eligible in this guest slice. Same hero types can fight on opposing sides; the five in a single team must differ. Slots 1–2 are the front row; 3–5 are the rear.

The Go use case resolves the opponent and both teams' stats and abilities from the canonical immutable content artifact. A modified roster cannot quietly share its version. The server generates an independent battle ID and seed and runs the same engine as the developer CLI. HTTP 200 contains the public replay directly. Clients apply its events in sequence; they never invent winners or substitute local simulation when the service is offline.

```sh
curl -fsS http://localhost:8080/api/v1/battles/simulate \
  -H 'Content-Type: application/json' --data-binary @contracts/api/v1/examples/simulate-request.json
```

| HTTP | error.code | Meaning |
|---|---|---|
| 400 | invalid_request | Bad JSON, duplicate, missing, unknown or incorrectly typed property |
| 405 | method_not_allowed | Use POST |
| 413 / 415 | request_too_large / unsupported_media_type | Limit 4096 bytes; JSON required |
| 422 | invalid_formation | Provide exactly five distinct slots 1..5 and five distinct heroes |
| 422 | unknown_hero / unknown_encounter | Unknown member of the curated catalog |
| 503 | simulation_busy / simulation_unavailable | Capacity exhausted or deadline reached; no result |
| 500 | simulation_failed | Internal simulation failure; do not fabricate an outcome |

Responses are not cacheable. Errors use `{"error":{"code":"…"}}`. Guest trials are bounded, non-persistent calls, not an online PvP or a production economy service.

## Local reproducibility

Run from the repository root. Start the server using the checked-in canonical roster:

```sh
cd backend
BATTLE_CATALOG_PATH=../content/catalog/v1/roster.json HTTP_ADDR=127.0.0.1:8080 go run ./cmd/api
```

With a built frontend, also set `FRONTEND_DIST=../frontend/dist` to serve game assets and API from one origin. The existing storage readiness route still depends on the configured database. The trial itself does not mutate a database.

For a reproducible local developer replay (not a public request option):

```sh
cd backend
go run ./cmd/battle-trial \
  -request ../contracts/api/v1/examples/simulate-request.json \
  -battle-id b-000102030405060708090a0b0c0d0e0f \
  -seed 1011121314151617 > replay.json
```

Without either local reproducibility flag, CLI uses fresh cryptographic randomness. Both flags must be provided together if reproducing. The server always generates both values internally. Guest snapshots are resolved from the immutable roster per call; they are not yet persisted. The response is the complete public battle.v2 replay; store that replay if you need to watch it later.

## Persistent guest identity

Call `POST /api/v1/session/guest` with no body or query string on the game's origin. Keep browser cookies enabled. A new profile responds 201; a recognized credential returns 200 with the very same ID and creation timestamp. This is separate from the anonymous battle trial. Profile and inventory reads use the cookie only, never a request-supplied owner ID. An unknown, expired or revoked credential returns 401: the server does not silently replace it with an empty inventory. The user can intentionally clear the cookie to create a different guest. Data remain in PostgreSQL; losing the credential loses access in this guest-only phase.

The host-only, HttpOnly cookie is Secure and SameSite=Lax, valid for 30 days from issue with no sliding refresh. Serve the game and API over HTTPS on the same origin; Chromium loopback is supported for tests. Cross-origin browser writes are rejected. Personalized responses, including errors, must not be cached. PostgreSQL stores the digest of a random 256-bit bearer, never the clear bearer. Do not log cookie headers. Apply the numbered SQL migrations in order before enabling traffic.

The hosted Product E2E job runs two Chromium contexts against the compiled API and PostgreSQL, restarts that process with the browsers still open, and checks distinct fixture items, ownership and revocation/expiry. Sanitized guest evidence is in the guest Allure report under the browser-evidence artifact; the security assertions do not publish bearer values or session traces.

## Wallet projection

`GET /api/v1/profile/wallet` uses that same secure guest cookie and rejects all query parameters and request bodies. Returns e.g. `{"coins":"0"}` with private/no-store caching. The decimal string represents a nonnegative signed-64-bit integer without browser rounding. The authenticated server-side gameplay use cases own all postings; this API cannot grant, spend or select another player's wallet.

### Stateful campaign (#69)

`GET /api/v1/campaign` returns the authenticated player's versioned map, actual owned
hero levels and encounter previews. Its statuses are `locked`, `available` and
`cleared`; an AND junction opens only after every prerequisite clear. Unlike the
anonymous trial, `POST /api/v1/campaign/battles` requires the guest cookie,
`Idempotency-Key` and `X-Expected-Profile`. Send only `nodeId` and the five `{slot,heroId}` picks. Keep the
key for a transport retry; generate a new key for an intentional rematch.

The server plays the shared `classic-skills-v2` simulation using stored levels and
the published node seed/defenders. The envelope contains the v2 replay in `battle`,
plus `nodeId`, `firstClear`, and `coinsGranted`. It commits the replay, first-clear
record, any idle-rate checkpoint and coin journal together. A lost response can
be retried after restart; retries never recalculate from newer levels. A defeat,
draw, or new win on an already cleared node grants zero coins. No public money,
ownership, seed, level, outcome, or wall-clock override exists.


### Identity continuity on every command

Capture the guest bootstrap response `id` with the intent and idempotency key.
Every campaign battle, idle claim and hero upgrade POST requires exactly one
`X-Expected-Profile` header containing that canonical UUID. The same optional
header protects private profile, inventory, wallet, campaign, idle and upgrade GET
projections. Missing mandatory, malformed or repeated headers return 400
`invalid_request`. Invalid bearer returns 401; a valid bearer mapped to a
different UUID returns 409 `profile_changed` before receipt lookup, data read or
mutation. No identity data is included in that error; the header is a
precondition, **not** an owner selector or credential. Never update a pending
command's expected UUID when the cookie changes. Re-bootstrap deliberately and
only retry that command when its original profile is active. The session-entry
endpoint itself remains unbound for initial identity discovery or recovery.

### Earned recruitment

`GET /api/v1/profile/recruitment` reads one owner's snapshot. `newBp` is the
sum of missing hero weights; `selectable` excludes owned heroes, including
when the pool is full. Show the selectable set and price before confirmation.
A true `choiceRequired` disables the ordinary draw. Affordability depends on
earned `tickets` only. No real-money resource, payment request or fallback.

`POST` to the same URL with a fresh `Idempotency-Key`, the identity observed
during bootstrap (`X-Expected-Profile`), and the displayed
`X-Recruitment-Quote`. The two [accepted intents and receipt](recruitment.schema.json)
contain no price override, profile selector or randomness. On 412 refresh terms
and ask the player again. On ambiguous transport failure, retain the original
key, identity, quote and intent; retry returns the saved bytes, not a new draw.
`GET /api/v1/campaign` includes the actual L1 recruit after the commit.

### Wave2 isolated training

`POST /api/v1/battles/wave2/simulate` accepts exactly two five-hero formations, `attackers` and `defenders`, each with distinct slots 1–5 and distinct hero IDs. The twenty IDs are defined by the immutable starter, Shoal and Wave2 extensions. Same hero on opposing sides is legal. The endpoint uses server-generated entropy and native classic-skills-v2 at L1/R0 without equipment. It is anonymous even when cookies are supplied; it has no profile, persistence, wallet, recruitment or reward port. No player receives a Wave2 hero or any resources. Reject unknown or duplicate IDs/slots, unknown/duplicate fields, query selectors, nulls and injected stats/levels/seeds. Every response identifies the full catalog `roster.v1-shoal.v1-wave2.v1`, including all-starter exhibition matches. The old anonymous trial and authenticated campaign/practice remain separate. The content path may be set by `WAVE2_CATALOG_PATH`; the immutable file is required and digest-pinned (startup fails closed rather than falling back).


### Classic effects isolated training (battle.v3)

POST /api/v1/battles/effects/simulate is an autonomous, reward-free 5×5
exhibition on classic-effects-v3, not campaign or an owned practice session.
Both sides contain five distinct slots and heroes from the ten reviewed
starter IDs. No rank, equipment, profile, seed, overrides, version negotiation
or manual command is accepted. Same hero may appear on opposing teams.
The result is the versioned battle.v3 presentation recording; v2 URLs and
stored receipts keep their original meaning and bytes.

The server requires immutable enhanced/v1/effects.json and kits.json alongside
the existing three source catalogs. ENHANCED_EFFECTS_PATH and ENHANCED_KITS_PATH
override deployment location only, not the digest or approved data. Invalid
catalog startup fails closed. Native API and the stateless Go WASM host use
the same request/service/serializer; Worker bindings are separate from the
normal player's browser renderer. The latter consumes settled replay events
without running a second simulator.
