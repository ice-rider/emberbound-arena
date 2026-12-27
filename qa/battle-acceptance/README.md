# Stage 01 · browser playtest

Build the real frontend, then run in `qa/`:

```sh
npm ci --ignore-scripts
npx --no-install playwright install --with-deps chromium webkit
npx --no-install playwright test -c battle.config.mjs
npx --no-install allure generate --clean --single-file out/battle-allure-results -o out/battle-report
node assert-battle-evidence.mjs
```

The runner starts the repository's Go HTTP service on loopback and serves the production frontend from that same origin. No network interception, substitute client engine, synthetic replay, remote account, payment or device runner. Start each run with an empty report directory. Tests run once, without retry. A failure is not a pass because a screenshot exists.

* **Chromium, portrait/touch:** play Sluice Echo, change only positions of the same five fighters, play again and see a different outcome.
* **Chromium, desktop/keyboard:** play Kite Crossing; inspect a fighter, pause and resize, switch to 2× and replay from the outcome without a second POST.
* **WebKit, portrait/touch:** play Amber Weir through its outcome. This is WebKit on Linux, **not Safari on an iPhone**.

On one real paint, a diagnostic wrapper forwards every Canvas call unchanged and records the source atlas row and transformed location. The test compares ten on-screen drawn figures to the Go result; merely reporting five allies and five enemies in the HUD is not sufficient. Screenshots must still be examined by a reviewer for occlusion, legibility and art quality.

Desktop diagnostics are a short, real-clock sample of requestAnimationFrame intervals, renderer task CPU and GPU-process CPU (if a single unchanged GPU process was visible), browser version, GPU identity and acceleration flags. These metrics describe that cloud run only: rAF is not physical display FPS, GPU-process CPU is not GPU utilization, and there is no hardware-GPU utilization estimate. Results are not a benchmark of the user's laptop or phone. No arbitrary CPU/FPS threshold is used as a correctness gate.
