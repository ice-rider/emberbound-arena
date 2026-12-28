# Collection economy audit

Run `python3 collection-audit/journey.py out/bin/guest-api` from qa with
`CAMPAIGN_TEST_DSN` pointing **only to a disposable PostgreSQL database** migrated
through the current schema. The binary must be the repository's real `backend/cmd/api`.
The harness opens two new local test accounts, exercises authenticated HTTP and
restarts the process; direct SQL is read-only and used only to observe results.
No paid currency, outbound provider, random seed override or mock fight is used.

The six published chapter-one encounter seeds and fixed legal formations determine
the first-clear path. Elective recruitment uses three honestly earned tickets to
choose Avren. A real gear instance and Vey's promotion affect the archived input to
a changed campaign formation. The free practice trial raises Avren's effective
level only. The oracle checks every coin line and its running balance,
ticket grants/spends, owned items, rank, recruits and the exact operation-key set.

For **each** allowed command it checks a stale owner, byte-identical same-key retry,
and a same-key/different-intent conflict. Rejections and retries must leave sixteen
economic, archive and receipt tables unchanged. The other profile can legally use
the same keys for its own rewards. After an actual API restart every retained
receipt is replayed and both owners' final states must match. This journey does
not prove functionality of Redis; it is not authoritative here. The separate daily
cycle suite exercises an actual Redis outage. No browser actions or visual
assertions are counted in this API journey.

Allure output is one connected scenario with eight timed steps and the reconciled
ledger attachment; repeated runs are not additional product cases.

## Native browser journey

From `qa/`, after building the native frontend and production API into
`out/bin/guest-api`, run
`COLLECTION_AUDIT_TEST_DSN=... npx --no-install playwright test -c collection-audit.config.mjs`.
Use a migrated, **disposable** PostgreSQL database only. The test owns its
loopback server process (port 4197) and restarts it without replacing the DB.
There is one coherent browser case per viewport (320 × 568 and 1440 × 900).
Two prerequisite first clears happen through authenticated public HTTP with
published combat inputs; they do not grant any synthetic currency or items.
The third ticket is earned in the real native 5×5 animation, followed by
named recruitment, one real lost recruitment response and exact recovery,
ownership of the actual earned item, a coin-funded hero level, selection
of the changed formation, and a complete native replay. Independent SQL
readback confirms the archived gear and level, each coin line, both wallet
and ticket totals, and 16 table fingerprints per owner. The suite also
replays every command after a real process restart and verifies that the
stale owner cannot replay the former owner's receipts.

The API audit and browser report are distinct scopes, not a combined count
of unrelated tests. Generate the native report with
`npx --no-install allure generate --clean --single-file out/collection-audit-ui-allure-results -o out/collection-audit-ui-report`.
