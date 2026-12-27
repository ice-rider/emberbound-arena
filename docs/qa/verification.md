# Mandatory product verification

Every pull request, including forks and documentation-only changes, runs on **standard GitHub-hosted Ubuntu 24.04**. No self-hosted runner, deployment, secrets, payment calls, write-scoped token, PR comments or pull_request_target. Checkout does not persist credentials. Temporary PostgreSQL/Redis volumes belong only to the isolated Compose project and are destroyed after each cold start. A hosted VM is discarded after the job; failure to obtain an external dependency or vulnerability data fails its job.

## Checks and reporting

Require **Product CI / required** (exact job/check name) and **PR contract** on develop. The aggregate observes every job with always(): failure, cancellation, omission and skip cannot count as success. The .github/product-ci.required marker is enforced both on the current checkout and the PR base. Changes to workflows still require review; this is not an immutable external ruleset.

| Job | What actually runs |
| --- | --- |
| Product entrypoints | Marker, committed manifest/lockfile, required seven scripts; negative regression tests on missing/duplicate evidence, coverage accounting, removed activation and skipped dependencies. |
| Go quality and tests | gofmt without writes, go vet, golangci-lint including staticcheck, govulncheck, readonly build, race-enabled units and separate statement coverage/HTML. |
| TypeScript quality and tests | Prettier, ESLint, FSD imports + isolated engine, typecheck, product unit tests and real LCOV followed by static production build and size budget. |
| Battle contracts and renderer model | Actual versioned Python schema/replay fixtures and Canvas model unit tests. These are not measurements of phone GPU FPS. |
| Storage integration | Real PostgreSQL, Redis and built API: migrations, isolated data, health/readiness and three clean starts. |
| Product E2E and Allure | Download the exact frontend dist from the TS job. Chromium: camp → battle → formation, formation order, browser history and return; 360×800 touch and 1366×768 keyboard/visible focus. Page geometry, reduced motion, resolved illustrations, axe checks on all three screens, all JS chunks gzip ≤ 256,000 bytes. |

Open **Checks → Product CI → Summary**. The aggregate prints measured Go statements and TS source lines separately. The browser job links the native **browser-evidence** artifact: open **product-report/index.html** offline for real journeys; the separate **report/index.html** covers the synthetic reporter harness only. There are also DX-friendly **go-coverage**, **ts-coverage**, and **product-dist** artifacts; retention seven days. The browser report is attempted even on test failure; missing results, missing/wrong traces or empty reports are themselves failures. Trace viewer: `npx playwright show-trace trace.zip`.

Product browser evidence contains only original artwork and the local test party; no accounts/tokens. Screenshots, traces and axe findings may contain screen state. Audit any future authenticated scenario before enabling capture. Raid gameplay, online guest persistence, purchasable items, real-device FPS and manual a11y audits are outside this baseline, not silently counted as covered.

## Repeat locally

With Node 24.24.0, Go 1.26.12, Python 3 + venv, Docker Compose and a Java runtime for Allure:

```sh
npm ci --prefix frontend
npm ci --prefix qa --ignore-scripts
(cd qa && npx --no-install playwright install --with-deps --only-shell chromium)
(cd frontend && npm run format:check && npm run lint && npm run lint:fsd && npm run typecheck && npm run test:coverage && npm run build && npm run test:e2e)
(cd qa && npm run report:product && node assert-product-evidence.mjs)
node --test qa/*.test.mjs prototypes/canvas-benchmark/scene.test.mjs
(cd contracts/battle/v1 && python3 -m venv /tmp/ember-contract-env && /tmp/ember-contract-env/bin/pip install -r requirements-test.txt && /tmp/ember-contract-env/bin/python -m unittest -v test_contract.py)
(cd backend && go vet ./... && go test -race -coverpkg=./... ./...)
bash infra/integration/verify.sh
```

Allure fixture failures can be exercised separately in a disposable checkout: change the displayed selected-member count in qa/fixtures/formation.html; verify both fixture cases fail with screenshot/trace while the product report is unaffected. Never bypass the checks for an empty fixture or absent product.

Current shell templates interpolate only checked-in static copy/art identifiers. Render future server- or user-supplied values via safe DOM text/attribute APIs; do not interpolate them into HTML templates.
