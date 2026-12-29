import { test, expect } from "@playwright/test";

const pathOf = (url) => new URL(url).pathname;
const art = (p) => p.startsWith("/art/battle/");
function observe(page) {
  const requests = [];
  page.on("request", (r) => requests.push(pathOf(r.url())));
  return requests;
}
for (const [width, height] of [
  [320, 568],
  [390, 844],
  [1440, 900],
]) {
  test(
    "Cold encounter, warm replay and 13-hero atlas isolation " + width,
    { tag: width === 1440 ? "@desktop-flow" : "@portrait-flow" },
    async ({ page }, info) => {
      await page.setViewportSize({ width, height });
      const requests = observe(page);
      const started = Date.now();
      const response = page.waitForResponse(
        (r) =>
          pathOf(r.url()) === "/api/v1/battles/simulate" && r.status() === 200,
      );
      await page.goto("/?mode=training#battle");
      const result = await (await response).json();
      await expect(page.locator(".eb-arena canvas")).toBeVisible();
      expect(result.initialFighters).toHaveLength(10);
      const coldMs = Date.now() - started;
      const cold = requests.filter(art);
      expect(cold).toContain("/art/battle/index.v1.json");
      expect(cold.some((p) => p.includes("/shoal-v1/"))).toBe(false);
      expect(requests.some((p) => p.includes("/hero-detail/"))).toBe(false);
      await page.getByRole("button", { name: "Сначала" }).click();
      await expect(page.locator(".eb-arena canvas")).toBeVisible();
      expect(requests.filter(art)).toEqual(cold);
      // Reward-free base training is real; exercise loader with actually shipped Shoal
      // sheets separately. No fake battle/result, profile, reward or artwork.
      const start = requests.length;
      const sheets = await page.evaluate(async () => {
        const { loadArt } = await import("/widgets/battlefield/assets.js");
        const folder = new URL("/art/battle/v1/", location.href);
        const load = () => loadArt(folder, ["orra", "avren", "liora"]);
        const a = await load(),
          b = await load();
        return {
          mixed: [
            a.sheetFor("orra").heroes.src,
            a.sheetFor("liora").heroes.src,
          ].map((s) => new URL(s).pathname),
          same: a.sheetFor("liora").heroes === b.sheetFor("avren").heroes,
        };
      });
      expect(sheets).toEqual({
        mixed: [
          "/art/battle/v1/heroes.webp",
          "/art/battle/shoal-v1/heroes.webp",
        ],
        same: true,
      });
      const requestsAfter = requests.slice(start).filter(art);
      expect(requestsAfter.sort()).toEqual(
        ["heroes.webp", "manifest.json", "portraits.webp"]
          .map((p) => "/art/battle/shoal-v1/" + p)
          .sort(),
      );
      await info.attach("cold-boot-network", {
        contentType: "application/json",
        body: JSON.stringify({
          viewport: [width, height],
          coldMs,
          cold,
          requestsAfter,
          serverCatalog: result.catalogVersion,
          transfer: await page.evaluate(() =>
            performance
              .getEntriesByType("resource")
              .filter((e) => e.name.includes("/art/battle/"))
              .map((e) => ({
                path: new URL(e.name).pathname,
                transferSize: e.transferSize,
                durationMs: e.duration,
              })),
          ),
        }),
      });
      await info.attach("actual-battle", {
        contentType: "image/png",
        body: await page.screenshot(),
      });
    },
  );
}
test(
  "Asset failure then navigation cancellation preserves real retry",
  { tag: "@portrait-flow" },
  async ({ page }, info) => {
    let seen = 0,
      proceed,
      arrived;
    const gate = new Promise((r) => (proceed = r)),
      pending = new Promise((r) => (arrived = r));
    const logs = observe(page);
    await page.route("**/art/battle/index.v1.json", async (route) => {
      seen++;
      if (seen === 1)
        return route.fulfill({
          status: 503,
          body: "test injected network failure",
        });
      if (seen === 2) {
        arrived();
        await gate;
      }
      return route.continue().catch(() => {});
    });
    await page.goto("/?mode=training#battle");
    await expect(page.getByRole("alert")).toContainText("503");
    await expect(page.locator(".eb-arena canvas")).toHaveCount(0);
    await page.getByRole("button", { name: "Повторить попытку" }).click();
    await pending;
    await page.evaluate(() => {
      location.hash = "camp";
    });
    await expect(page.locator(".patrol-unit")).toHaveCount(5);
    proceed();
    await page.locator("#action").click();
    await expect(page.locator(".eb-arena canvas")).toBeVisible();
    expect(seen).toBe(3);
    expect(logs.some((p) => p.includes("/shoal-v1/"))).toBe(false);
    // Cancel *inside* the optional sprite image download, then load the same
    // real files again. The interrupted decode must not count as a ready pack.
    let hit, finish;
    const imagePending = new Promise((r) => (hit = r)),
      release = new Promise((r) => (finish = r));
    await page.route("**/shoal-v1/heroes.webp", async (route) => {
      hit();
      await release;
      await route.continue().catch(() => {});
    });
    const first = page.evaluate(async () => {
      const { loadArt } = await import("/widgets/battlefield/assets.js");
      const ctl = new AbortController();
      window.addEventListener("test-cancel-art", () => ctl.abort(), {
        once: true,
      });
      try {
        await loadArt(
          new URL("/art/battle/v1/", location.href),
          ["liora"],
          ctl.signal,
        );
        return "resolved";
      } catch {
        return ctl.signal.aborted ? "cancelled" : "other-failure";
      }
    });
    await imagePending;
    await page.evaluate(() =>
      window.dispatchEvent(new Event("test-cancel-art")),
    );
    finish();
    expect(await first).toBe("cancelled");
    await page.unroute("**/shoal-v1/heroes.webp");
    expect(
      await page.evaluate(async () => {
        const { loadArt } = await import("/widgets/battlefield/assets.js");
        const a = await loadArt(new URL("/art/battle/v1/", location.href), [
          "liora",
        ]);
        return a.sheetFor("liora").heroes.naturalHeight;
      }),
    ).toBe(288);
    expect(
      logs.filter((p) => p.endsWith("/shoal-v1/heroes.webp")).length,
    ).toBeGreaterThanOrEqual(2);
    await info.attach("failure-cancel-retry-network", {
      contentType: "application/json",
      body: JSON.stringify(logs),
    });
  },
);
