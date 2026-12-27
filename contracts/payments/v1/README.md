# Payments / entitlements v1

**Stage 00 contract, not live billing.** No checkout, credential, real provider verifier, SDK, database driver or public HTTP handler ships here. Use the private Go application port `Service.Reconcile(ctx, authenticatedAccount, purchaseID)`; the proposed wire envelopes are in [contract.schema.json](contract.schema.json). The external integrator supplies the trusted server verifier. Until then `YandexGamesDonatAdapter{}` returns `provider_unavailable`; fake receipts exist only in tests.

## Authority and reconciliation

1. The shell asks the platform for availability, localized prices, purchase UI and pending purchase references. A user cancellation is a local UX outcome: do not reconcile or grant on cancel. Isolate SDK objects from the game core. Neither displaying a price nor receiving a browser success callback constitutes payment.
2. On return or recovery, the authenticated transport accepts only `{"purchaseId":"demo-order-1"}`. Reject unknown fields and malformed JSON; enforce a request size limit. Derive account from the session and provider/environment from deployment, never from the browser. The opaque ID is not a bearer credential. Restore by resubmitting each reference through the exact same path.
3. Before opening any transaction, the provider checks independent, authentic server evidence. It must bind the deployment/app, environment, provider, order reference, game account and SKU to the result. Unrecognised evidence or proof for another player is refused without disclosing ownership. A timeout does not overwrite existing state. A trusted pending response may be stored. Do not reserve a globally unique ID for an untrusted browser claim.
4. In a single transaction serialize the unique `(provider,purchase_id)`, including absent-row inserts. Follow ADR-001's account lock order. Conflicting immutable owner or SKU: fail closed. Resolve a new pending or verified SKU through the **server** catalog and freeze its grant specification. A first trusted revocation is terminal even when the SKU is unknown or discontinued: preserve owner and SKU, use an empty benefit, and create no ledger line. Never trust a client amount, entitlement, price, currency, timestamp, or success flag. Use separate verification environments and independent test/live ledgers.
5. For a trusted verification persist `verified`, append one entitlement grant and persist `granted` **in the same commit**. No other observer sees a partially granted transaction. The benefit in v1 is one named grant line with integer units; bundles need a versioned extension. If wallet settlement is added, enforce balance, immutable ledger and audit atomically. Use a unique grant-line key per purchase/operation. Do not mutate/delete old journal entries. A confirmed refund records a distinct compensating line for an existing grant, exactly once; a revocation before grant is a tombstone without a debit. Any handling of already-spent funds is a separate integrator/game-economy decision, not a forced negative balance.
6. Only acknowledge/consume with the platform **after durable commit**, when supported and certified by the integrator. A lost response retries reconciliation, never checkout; external acknowledgment retries independently. No production consumption or refund API is implemented. Do not log raw receipts, secrets or authentication tokens.

| Current | Trusted pending | Trusted verified | Trusted revoked |
|---|---|---|---|
| absent / pending | pending; no grant | verified → granted, add once | revoked; no debit |
| verified (recovery) | no regression | grant + mark granted atomically | revoked; no debit |
| granted | unchanged | unchanged | revoke, append reversal |
| revoked | unchanged | unchanged | unchanged |

## Suggested transport mapping

| Result / error code | HTTP | Caller action |
|---|---:|---|
| pending / verified | 202 | Show waiting; retry reconciliation with bounded backoff. Verified alone is not spendable. |
| granted / revoked | 200 | Refresh authoritative inventory; revoked is terminal. |
| invalid_request | 400 | Fix input. |
| unverified | 403 | No entitlement. Same denial for missing evidence / wrong owner. |
| purchase_conflict | 409 | Stop and investigate; don't reveal owner or SKU. |
| unknown_sku | 422 | Stop automatic retries; operator must reconcile catalog. |
| provider_unavailable / storage_unavailable | 503 | Retry same ID with bounded backoff. No new checkout. |

The JSON schema defines three separately addressable `$defs`: reconcileRequest, reconcileResult, failure. It does not expose a route by itself. Account authentication, rate limiting, receipt retention, SDK certification, SQL implementation and integration/concurrency tests against PostgreSQL remain upstream release requirements.
