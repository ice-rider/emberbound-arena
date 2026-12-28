// The same journey runs with real touch in portrait and a keyboard on desktop.
export function registerNavigationJourney({ test, expect, AxeBuilder }) {
  test("camp, battle and formation round trip", async ({ page }, info) => {
    const mobile = info.project.name === "portrait",
      viewport = page.viewportSize(),
      errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("**/*", (route) =>
      new URL(route.request().url()).origin === "http://127.0.0.1:4189"
        ? route.continue()
        : route.abort(),
    );
    expect((await page.goto("/?mode=training")).status()).toBe(200);
    const use = async (locator) => {
      if (mobile) await locator.tap();
      else {
        await locator.focus();
        await expect(locator).toBeFocused();
        await page.keyboard.press("Enter");
      }
    };
    async function audit(screen) {
      await expect(page.locator('nav [aria-current="page"]')).toHaveAttribute(
        "href",
        "#" + screen,
      );
      await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
      const layout = await page.evaluate(() => ({
        width: document.documentElement.scrollWidth,
        actionBottom: document
          .querySelector("#action,.eb-controls button")
          .getBoundingClientRect().bottom,
        navBottom: document.querySelector("nav").getBoundingClientRect().bottom,
        motion: getComputedStyle(
          document.querySelector(".world,.muster,.eb-arena"),
        ).animationName,
        targets: [...document.querySelectorAll("nav a,button,select")].map(
          (el) => el.getBoundingClientRect().height,
        ),
      }));
      expect(layout.width).toBe(viewport.width);
      expect(
        Math.max(layout.actionBottom, layout.navBottom),
      ).toBeLessThanOrEqual(viewport.height);
      expect(layout.targets.every((h) => h >= 44)).toBeTruthy();
      expect(layout.motion).toBe("none");
      const { violations } = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
        .analyze();
      await info.attach(screen + "-audit", {
        body: JSON.stringify({ layout, rules: violations.map((v) => v.id) }),
        contentType: "application/json",
      });
      await info.attach(screen + "-screen", {
        body: await page.screenshot(),
        contentType: "image/png",
      });
      expect(violations.map((v) => v.id)).toEqual([]);
    }
    await test.step("camp", async () => {
      await expect(page.locator(".patrol-unit")).toHaveCount(5);
      await expect(page.locator(".scout-face")).toHaveCount(5);
      await audit("camp");
      const receipt = page.waitForResponse(
        (r) =>
          r.request().method() === "POST" &&
          r.url().endsWith("/api/v1/battles/simulate"),
      );
      await use(page.locator("#action"));
      expect((await (await receipt).json()).initialFighters).toHaveLength(10);
      await expect(page.locator(".eb-arena canvas")).toBeVisible();
      await use(page.locator('nav a[href="#formation"]'));
    });
    const slot = (n) => page.locator('[data-slot="' + n + '"]'),
      ids = () =>
        page
          .locator("[data-slot]")
          .evaluateAll((list) => list.map((el) => el.dataset.hero));
    let expectedFormation;
    await test.step("formation", async () => {
      await expect(page.locator("[data-slot]")).toHaveCount(5);
      await expect(page.locator(".muster-pick")).toHaveCount(10);
      await audit("formation");
      const initial = await ids(),
        encounter = page.getByLabel("Столкновение");
      await expect(encounter.locator("option")).toHaveCount(3);
      await encounter.selectOption("kite-crossing");
      expect(await ids()).not.toEqual(initial);
      await encounter.selectOption("sluice-echo");
      expect(await ids()).toEqual(initial);
      await use(slot(0));
      await use(slot(1));
      expect((await ids()).slice(0, 2)).toEqual([initial[1], initial[0]]);
      await use(page.getByLabel("Сбросить строй"));
      expect(await ids()).toEqual(initial);
      await use(slot(1));
      await use(slot(1));
      expect(new Set(await ids()).size).toBe(5);
      const reserve = page.locator(".muster-pick[data-hero=drost]");
      await use(reserve);
      await use(slot(2));
      await expect(slot(2)).toHaveAttribute("data-hero", "drost");
      const source = page.locator(".muster-pick[data-hero=neme]");
      if (mobile) {
        const center = async (locator) => {
          const r = await locator.boundingBox();
          return {
            x: Math.round(r.x + r.width / 2),
            y: Math.round(r.y + r.height / 2),
          };
        };
        const cdp = await page.context().newCDPSession(page),
          from = await center(source),
          to = await center(slot(3));
        await cdp.send("Input.dispatchTouchEvent", {
          type: "touchStart",
          touchPoints: [from],
        });
        await cdp.send("Input.dispatchTouchEvent", {
          type: "touchMove",
          touchPoints: [to],
        });
        await cdp.send("Input.dispatchTouchEvent", {
          type: "touchEnd",
          touchPoints: [],
        });
        await cdp.detach();
      } else await source.dragTo(slot(3));
      await expect(slot(3)).toHaveAttribute("data-hero", "neme");
      await page.getByLabel("Фильтр по роли").selectOption("Поддержка");
      await expect(reserve).toBeVisible();
      await expect(page.locator(".muster-pick[data-hero=orra]")).toHaveCount(0);
      expectedFormation = (await ids()).map((heroId, i) => ({
        slot: i + 1,
        heroId,
      }));
    });
    await test.step("battle from server", async () => {
      const responsePromise = page.waitForResponse(
        (r) =>
          r.url().endsWith("/api/v1/battles/simulate") &&
          r.request().method() === "POST",
      );
      await use(page.locator("#action"));
      const response = await responsePromise;
      expect(response.status()).toBe(200);
      expect(response.request().postDataJSON()).toEqual({
        encounterId: "sluice-echo",
        formation: expectedFormation,
      });
      const result = await response.json();
      expect(result.contractVersion).toBe("battle.v2");
      expect(result.initialFighters).toHaveLength(10);
      expect(
        result.initialFighters.filter((f) => f.side === "defender"),
      ).toHaveLength(5);
      expect(
        result.initialFighters
          .filter((f) => f.side === "attacker")
          .map(({ slot, heroId }) => ({ slot, heroId }))
          .sort((a, b) => a.slot - b.slot),
      ).toEqual(expectedFormation);
      expect(result.events.length).toBeGreaterThan(0);
      await info.attach("server-result", {
        body: JSON.stringify(result),
        contentType: "application/json",
      });
      await expect(page.locator(".eb-arena canvas")).toBeVisible();
      await expect(page.getByRole("heading", { level: 1 })).toHaveText(
        "Эхо водосброса",
      );
      await expect(page.locator(".eb-kicker")).not.toContainText("ТЕСТОВАЯ");
      await expect(page.locator(".eb-armies")).toContainText("Союзники");
      await audit("battle");
      await use(page.getByRole("link", { name: /Состав/ }));
      await expect(slot(2)).toHaveAttribute("data-hero", "drost");
      expect(await ids()).toEqual(expectedFormation.map((p) => p.heroId));
    });
    await use(page.getByRole("link", { name: /Лагерь/ }));
    await page.waitForURL(
      (url) =>
        url.pathname === "/" &&
        url.searchParams.get("mode") === "training" &&
        url.hash === "#camp",
    );
    await expect(page.locator(".patrol-unit")).toHaveCount(5);
    const lineup = () => page.locator(".partystrip a").allTextContents();
    const before = await lineup();
    expect(before).toContain("Нэме");
    await use(page.getByRole("button", { name: "Следующее столкновение" }));
    await expect(page.locator(".world h1")).toHaveText(
      "Перевал бумажных змеев",
    );
    expect(await lineup()).toEqual(before);
    await use(page.getByRole("button", { name: "Предыдущее столкновение" }));
    await expect(page.locator(".world h1")).toHaveText("Эхо водосброса");
    expect(await lineup()).toEqual(before);
    if (mobile) {
      await page.setViewportSize({ width: 320, height: 568 });
      await use(page.locator('nav a[href="#formation"]'));
      await expect(slot(4)).toBeVisible();
      const slots = page.locator(".muster-unit");
      const boxes = await slots.evaluateAll((items) =>
        items.map((el) => {
          const r = el.getBoundingClientRect(),
            badge = el.querySelector(".muster-badge").getBoundingClientRect();
          const hit = document.elementFromPoint(
            badge.x + badge.width / 2,
            badge.y + badge.height / 2,
          );
          return {
            left: r.left,
            right: r.right,
            top: r.top,
            bottom: r.bottom,
            correctLabelHit: el.contains(hit),
          };
        }),
      );
      for (const [i, box] of boxes.entries()) {
        expect(box.correctLabelHit).toBe(true);
        expect(box.bottom - box.top).toBeGreaterThanOrEqual(44);
        for (const other of boxes.slice(i + 1))
          expect(
            box.right <= other.left ||
              other.right <= box.left ||
              box.bottom <= other.top ||
              other.bottom <= box.top,
          ).toBe(true);
      }
    }
    expect(errors).toEqual([]);
  });
}
