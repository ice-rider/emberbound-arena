# PR verification matrix

Open the PR’s **Checks → QA evidence → Summary**. The download link opens the native GitHub Actions artifact (7 days; GitHub may require sign-in). Unzip and open `report/index.html` offline; error/stack, steps, duration, viewport, screenshots and traces appear under each failed test. Open traces locally with `npx playwright show-trace <trace.zip>`. No public report hosting or token with PR write access.

| Boundary | Test / failure mode | Release gate and evidence |
|---|---|---|
| Domain Go | deterministic combat and RNG, reward caps, invalid commands | Go unit/race failures block; statement-weighted profile and navigable HTML when backend exists |
| UI TypeScript | domain presentation, async/failed actions, stale state, roster selection | separate TS line coverage, optionally HTML; `frontend/package.json` supplies `test:coverage` and `coverage/lcov.info`; missing instrumentation shows N/A, never counted as a pass |
| Adapter integration | real ephemeral PostgreSQL/Redis, migrations, constraints, expiry, retry/idempotency | QA-08 separate check, no production data, no mocks instead of datastore |
| Browser report plumbing (today) | click a static synthetic roster toggle twice at mobile 390×844 and desktop 1366×768 | incorrect visible count fails the Chromium tests at both viewport sizes; Playwright trace and PNG retained on failure, Allure generated even on red |
| Online product E2E (when vertical slice is runnable) | guest session → recruit via seeded test account → compose party → server-recorded result → reload; error/retry | assert returned/persisted state, not just HTTP 200; future integration, fixture is **not** substitute |
| Performance (vertical slice) | compressed cold download, Android-like viewport, frame pacing across combat and idle | report p50/p95 interval and p95 input latency across ≥3 identical runs with device/browser/CPU/network settings; freeze budgets after recording baseline; desktop hosted measurements are not device FPS |

No averaged Go+TS percentage. Go measures instrumented statements, TS unique covered source lines. Lack of a source report means **N/A**. The fixture never contributes to either numerator. Net-new gameplay tests and performance thresholds must be added by their owning stories.

## Reproduce the evidence

```sh
cd qa
npm ci
npx playwright install --with-deps --only-shell chromium
npm test
npm run report   # requires a Java runtime, writes out/report/index.html
node summary.mjs
```

On an isolated branch, change the selected text in `qa/fixtures/formation.html` from `1 selected` to `0 selected` without changing the assertion. This reproduces a real mismatch in two viewports. Restore the text to go green. Version history of the QA PR links the red and green runs.

## Artifact privacy

This fixture uses only version-controlled fictional values, an isolated browser context with intercepted network requests, no login state, no production URLs, and no credentials. Upload an allowlisted set of generated files only, not the workspace or full environment logs. Traces can contain request headers, URLs, screenshots and DOM values. New authenticated product flows must use disposable synthetic identities, no actual provider tokens or payments; with sensitive inputs, exclude trace/screenshot for the scenario instead of relying on GitHub log masking. Review exported artifacts before enabling capture for each new boundary.

## Activation and ownership (#16)

- **Backend** (`backend/go.mod`): formatting with gofmt, go vet, golangci-lint with staticcheck, govulncheck (version-pinned CLI), readonly production build, unit/race and statement coverage. Storage integration remains the independent real PostgreSQL/Redis workflow. Vulnerability data needs network; an unavailable scanner does not count as passing.
- **Frontend** (`frontend/package-lock.json`): implement actual `format:check` (Prettier), `lint` (ESLint), `lint:fsd` (architecture/import boundaries), `typecheck` (TypeScript), `test:coverage` (unit tests + LCOV), `build` (production dist), and `test:e2e` (Playwright user journey). Missing scripts produce a named **NOT ACTIVE** readiness summary and skipped web quality job.
- Built product gate: assert a visible main landmark in portrait, no horizontal overflow, zero serious/critical automated WCAG A/AA findings, and ≤250 KiB total gzipped emitted JavaScript (all lazy chunks included, gzip level 9). Reports record measured bytes/rule IDs. This is a conservative repository budget, not an observed phone benchmark or equivalent to an accessibility audit. Keep production credentials and private accounts out of E2E.
- **Activation is mandatory for #16:** add tracked marker `.github/product-ci.required` when the product modules and scripts are delivered. From that commit, missing backend or TS entrypoints make “Detect product quality gates” red. Review must inspect script implementations, verify a genuine product run and require the QA evidence, Go quality, web quality and storage integration checks before release. Reporting fixture success is not product acceptance.

The activation marker is checked both in the reviewed checkout and in the immutable pull request base commit; silently deleting a previously active gate fails. GitHub branch protection must separately protect changes to the gating workflow itself. A passing fixture without exactly one desktop and one portrait result plus nonempty offline Allure HTML is a reporting failure. In #16 wire artifact capture for the frontend-owned actual journey (Allure JSON, diagnostics and trace), in addition to the built-shell accessibility report.
