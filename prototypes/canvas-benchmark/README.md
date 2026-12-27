# Lightweight renderer probe: Canvas 2D
Ten original raster sprites (five per team) move on a fixed 3.1-second trace. A 64×64 offscreen atlas entry per sprite is drawn once at startup. The visible canvas follows CSS viewport dimensions and caps its backing-store ratio at 2. There are no application dependencies, generated assets, fonts, build step or external requests.

## Recorded baseline
2026-12-27 UTC, cloud Linux x86_64, AMD EPYC 9V45, 9 logical CPUs available, 10,206,448 kB RAM visible. Chrome for Testing headless shell 151.0.7922.34, Playwright 1.62.0, hardware acceleration disabled. Runs were sequential. Device-pixel ratios were emulated, not devices.

| CSS viewport | DPR → backing | 30 s frame intervals | rAF interval p50 / p95 | JS draw submission p50 / p95 | cold / warm load |
|---|---|---:|---|---|---|
| 360×800 | 3 → 2 (720×1600) | 1,801 | 16.7 / 16.7 ms | 0.1 / 0.3 ms | 40.7 / 18.2 ms |
| 1366×768 | 1 → 1 (1366×768) | 1,801 | 16.7 / 16.7 ms | 0.1 / 0.3 ms | 19.7 / 15.6 ms |

Runtime HTML + JS: **4,652 bytes raw; 2,375 bytes gzip-9** (sum of per-file compression, not the configuration of the test server). Cold HTTP transfers measured 1,045 + 4,207 bytes including browser-accounted overhead; warm transfers measured zero. Source digests, exact durations, sample counts and 0.1 ms frame-interval histograms are in [evidence.json](evidence.json). No account, traffic capture, identifying data or game assets are involved.

## Method and limitations
- One fresh isolated browser context per viewport with the browser process already running; cold is first navigation, warm is a second tab in the same context. The test serves static files from loopback with an explicit one-hour browser cache; this is **not** cold browser startup, mobile networking or CDN latency. One load sample of each kind per viewport.
- Only the warm page renders for the full measurement. After the first rAF tick, retain every inter-tick delta until elapsed time first reaches 30 s. No synthetic browser clock, sleeping to emulate frames, or outlier removal. Nearest-rank p50/p95 before histogram rounding. The single run per viewport is a baseline rather than an SLA.
- rAF cadence reflects the scheduler, not end-to-end presentation. Submission samples measure scene calculation + enqueueing drawing commands; they exclude deferred raster/compositor work. A physical phone, GPU power, overdraw in production assets, networking, combat simulation and thermal throttling have not been tested.
- Decision: keep the current prototype on Canvas2D, without an engine dependency. Repeat on the actual lowest-target phone with production-sized sprites/effects before setting a performance budget or ruling out WebGL.

## Reproduce
From this directory:
```sh
node --test scene.test.mjs
python3 -m venv .venv
. .venv/bin/activate
pip install playwright==1.62.0
playwright install chromium
python measure.py > repeat.json
```
For a preinstalled Chromium or headless shell, supply `CHROMIUM=/absolute/path/to/executable` instead of installing the bundled browser. Binary/version affect results. Open manually via `python3 -m http.server 8000 --bind 127.0.0.1` and navigate to `http://127.0.0.1:8000`. Keep the tab visible; the footer reports p50/p95 after 30 seconds.

Automated tests: 3/3 Node tests for DPR, formation and nearest-rank quantiles; the real-browser measurement additionally asserts cold/warm module transfer, canvas dimensions, entity count and sample duration for each viewport.
