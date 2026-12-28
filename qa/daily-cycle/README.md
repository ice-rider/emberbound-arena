# Daily-cycle acceptance (#75)

One HTTP journey with two isolated guests. Uses the **actual production API binary**, PostgreSQL, Redis and the real 5v5 simulator. The only substitution is the database clock, local to the newly created test database. Advances come only from the fixture, never from a browser parameter or an application test endpoint. No wallet top-up, pre-earned level, direct write to player tables or simulated combat.

The fixture provisions authenticated localhost services in a new private directory. It only stops its own processes. Redis is disposable; the balance, clear history and upgraded stats must survive its unavailability. The current native wallet/campaign paths deliberately do not require Redis. This verifies that invariant, not a Redis-backed feature. Stale commands carrying guest A's expected ID under guest B's actual cookie must be rejected, including guarded private reads; legitimate commands for B may then reuse the rejected keys without poisoning its receipts. The acceptance checks game APIs; visual and affordability UI checks belong to the separate browser journeys.

Requirements: Node 24, project Go toolchain, PostgreSQL server tools (`pg_config --bindir`), Redis server/CLI. From the repository root:

```sh
mkdir -p qa/out/bin
(cd backend && go build -mod=readonly -trimpath -o ../qa/out/bin/guest-api ./cmd/api)
cd qa
npm ci --ignore-scripts
node clean-results.mjs daily
npx --no-install playwright test -c daily.config.mjs
npx --no-install allure generate --clean --single-file out/daily-allure-results -o out/daily-report
```

Open `qa/out/daily-report/index.html`. The real reporter includes six journey steps and the measured balance/combat evidence without session cookies or profile IDs. Go/TypeScript coverage are separately measured; this scenario is not a unit coverage percentage.
