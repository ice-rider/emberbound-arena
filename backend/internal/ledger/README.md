# Economic commands

PostgreSQL is the only resource authority. A profile starts at zero; there is no public credit/debit endpoint. `GET /api/v1/profile/wallet` returns the authenticated player's coin balance as an exact decimal string.

## Integrating a gameplay use case

1. An inbound adapter validates the request. Pick the operation name and positive schema version **on the server**. Call `ledger.NewCommand(key, kind, version, normalizedIntent)` on a typed value: e.g. a node + canonical formation, a hero instance, or an empty claim intent. Do not include an owner, predicted reward, current level, current time, or raw request JSON.
2. In the composition root, bind the feature's own repository interface with `ledgerpg.New(db, func(tx *sql.Tx, owner string) FeaturePorts { … })`. Each repository uses only this SQL transaction and scopes its reads and writes to the bound owner. Do not use another pool, call this service recursively, or emit irreversible external side effects in the callback.
3. `ledger.Service[FeaturePorts].Execute(ctx, cookie, command, work)` authenticates the cookie using the guest service. The storage adapter locks the guest profile row before reading the completed command. A retry returns the saved JSON bytes **without executing work**, even after restart. A changed kind, version or normalized intent returns `ledger.ErrConflict` (HTTP producers map to 409). Database and transient failures are not remembered as outcomes.
4. Inside `work`, read and write feature state through `tx.Ports()`. Use `tx.Post(ctx, ledger.Coins, signedDelta, reason)` for each nonzero server-computed adjustment; the return value is the balance after that line. A posting error aborts the transaction, even if a callback ignores the error. Return the final JSON response (up to 256 KiB) and nil to commit, or an error to roll everything back. For large battle replays persist the replay and its ID in the same transaction, and journal its stable receipt/reference rather than an unbounded timeline.
5. The idempotency key protects delivery, **not gameplay eligibility**. A first clear must additionally check/insert a unique (owner,node) on the same transaction before any credit. An idle claim reads the server clock after the profile lock and advances the same cursor; even zero reward may commit a no-post response. Growth validates ownership, current level and catalog cost then debits and advances the hero atomically. Two distinct keys must not grant the same occurrence twice.

Only coins are enabled in stage 2. Account writers take the same row lock; no Redis lock, expiring replay keys, client-controlled amounts or payment side effects. Changes to economic history are compensating postings rather than UPDATE/DELETE. The authoritative wallet projection reconciles to the sum of its signed entries.

## Verification

Apply `backend/migrations/*.sql` in order to a **disposable** PostgreSQL database. From `backend/`, run:

```sh
LEDGER_TEST_DSN='<disposable-postgres-dsn>' go test -count=1 -race -v ./internal/ledger...
```

The two integration scenarios use fresh real guest profiles, 20 simultaneous commands, a second OS process, concurrent distinct spending keys, changed payload/kind/version, separate accounts, immutability and overflow. A failure injected after writing both a posting and an owned item leaves neither committed. The required hosted storage job executes these real transactions in its disposable Compose network. Its run is separate from the Go unit-coverage artifact.
