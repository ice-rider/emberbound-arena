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
