import { performance } from "node:perf_hooks";
import { arch, cpus, platform, release } from "node:os";

// Observe only one complete scene paint. No game state, clock or network response is edited.
export async function inspectSpritePaint(page) {
  return page.evaluate(
    () =>
      new Promise((resolve, reject) => {
        const canvas = document.querySelector(".eb-arena canvas");
        const ctx = canvas?.getContext("2d");
        if (!ctx) {
          reject(Error("Battlefield canvas is missing"));
          return;
        }
        const original = ctx.drawImage;
        let active = false;
        const draws = [];
        const timeout = setTimeout(() => {
          delete ctx.drawImage;
          reject(Error("No complete battlefield paint"));
        }, 5000);
        ctx.drawImage = function (source, ...a) {
          const result = original.call(this, source, ...a);
          if (source instanceof HTMLCanvasElement && a.length === 4) {
            if (active) {
              clearTimeout(timeout);
              delete this.drawImage;
              resolve(draws);
            }
            active = true;
          } else if (
            active &&
            source instanceof HTMLImageElement &&
            new URL(source.src).pathname.endsWith("/heroes.webp") &&
            a.length === 8
          ) {
            const transform = this.getTransform();
            const p = transform.transformPoint({
              x: a[4] + a[6] / 2,
              y: a[5] + a[7] / 2,
            });
            draws.push({
              pack: new URL(source.src).pathname.split("/").at(-2),
              row: a[1] / a[3],
              pose: a[0] / a[2],
              x: Math.round(p.x),
              y: Math.round(p.y),
              width: Math.abs(a[6] * transform.a),
              height: Math.abs(a[7] * transform.d),
              visible:
                p.x >= 0 &&
                p.x < canvas.width &&
                p.y >= 0 &&
                p.y < canvas.height &&
                this.globalAlpha > 0,
            });
          }
          return result;
        };
      }),
  );
}

// With the real, unmodified wall clock at 1x. CDP TaskDuration is renderer main-thread
// task time, not the whole machine's CPU. GPU-process CPU time is not GPU utilization.
export async function measureLiveFrames(page, browser, seconds = 2) {
  const renderer = await page.context().newCDPSession(page);
  const browserSession = await browser.newBrowserCDPSession();
  try {
    await renderer.send("Performance.enable");
    const perf = async () =>
      Object.fromEntries(
        (await renderer.send("Performance.getMetrics")).metrics.map(
          ({ name, value }) => [name, value],
        ),
      );
    const proc = async () =>
      (await browserSession.send("SystemInfo.getProcessInfo")).processInfo;
    const system = await browserSession.send("SystemInfo.getInfo");
    const start = await perf(),
      startProc = await proc();
    const t0 = performance.now();
    const sample = await page.evaluate(
      (ms) =>
        new Promise((resolve) => {
          const times = [];
          function tick(t) {
            times.push(t);
            if (t - times[0] < ms) requestAnimationFrame(tick);
            else resolve(times);
          }
          requestAnimationFrame(tick);
        }),
      seconds * 1000,
    );
    const elapsed = (performance.now() - t0) / 1000;
    const end = await perf(),
      endProc = await proc();
    const deltas = sample
      .slice(1)
      .map((t, i) => t - sample[i])
      .sort((a, b) => a - b);
    const duration = (sample.at(-1) - sample[0]) / 1000;
    const gpuEnd = endProc.filter((p) => p.type.toLowerCase() === "gpu");
    const gpuStart = startProc.filter((p) => p.type.toLowerCase() === "gpu");
    const gpuDelta =
      gpuEnd.length === 1 && gpuStart[0]?.id === gpuEnd[0].id
        ? gpuEnd[0].cpuTime - gpuStart[0].cpuTime
        : null;
    return {
      browser: browser.version(),
      os: platform() + " " + release() + " " + arch(),
      cpuModel: cpus()[0]?.model,
      logicalCpusVisible: cpus().length,
      viewport: page.viewportSize(),
      renderer: system.gpu.auxAttributes?.glRenderer ?? null,
      compositor: system.gpu.featureStatus?.gpu_compositing ?? null,
      canvas2d: system.gpu.featureStatus?.["2d_canvas"] ?? null,
      durationSeconds: duration,
      frames: deltas.length,
      rafPerSecond: deltas.length / duration,
      frameMedianMs: deltas[Math.floor(deltas.length / 2)],
      frameP95Ms: deltas[Math.ceil(deltas.length * 0.95) - 1],
      framesOver33ms: deltas.filter((n) => n > 33.34).length,
      mainThreadCpuPercentOneCore:
        ((end.TaskDuration - start.TaskDuration) * 100) / elapsed,
      gpuProcessCpuPercentOneCore:
        gpuDelta === null ? null : (gpuDelta * 100) / elapsed,
      heapUsedBytes: end.JSHeapUsedSize,
      hardwareGpuBusyPercent: null,
      note: "Cloud browser. rAF is a cadence proxy, not present rate. CPU percentages are process CPU equivalents for the sampled interval; GPU hardware time is not exposed. Not a phone or physical GPU benchmark.",
    };
  } finally {
    await renderer.detach();
    await browserSession.detach();
  }
}
