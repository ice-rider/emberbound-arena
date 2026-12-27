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
    expect((await page.goto("/")).status()).toBe(200);
    const use = async (locator) => {
      if (mobile) await locator.tap();
      else {
        await locator.focus();
        await expect(locator).toBeFocused();
        await page.keyboard.press("Enter");
      }
    };
    for (const screen of ["camp", "battle", "formation"]) {
      await test.step(screen, async () => {
        await expect(page.locator('nav [aria-current="page"]')).toHaveAttribute(
          "href",
          "#" + screen,
        );
        await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
        if (screen === "formation") {
          await expect(page.locator("[data-slot]")).toHaveCount(5);
          await expect(page.locator(".muster-pick")).toHaveCount(10);
        } else
          await page.locator(".plate img").evaluate((image) => image.decode());
        const layout = await page.evaluate(() => ({
          width: document.documentElement.scrollWidth,
          actionBottom: document
            .querySelector("#action")
            .getBoundingClientRect().bottom,
          navBottom: document.querySelector("nav").getBoundingClientRect()
            .bottom,
          motion: getComputedStyle(document.querySelector(".leaf,.muster"))
            .animationName,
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
        if (screen === "formation") {
          const slot = (n) => page.locator('[data-slot="' + n + '"]'),
            ids = () =>
              page
                .locator("[data-slot]")
                .evaluateAll((list) => list.map((el) => el.dataset.hero));
          const before = await ids();
          await use(slot(0));
          await use(slot(1));
          expect((await ids()).slice(0, 2)).toEqual([before[1], before[0]]);
          await use(slot(1));
          await use(slot(1));
          expect(new Set(await ids()).size).toBe(5);
          const reserve = page.locator(".muster-pick[data-hero=drost]");
          await use(reserve);
          await use(slot(2));
          await expect(slot(2)).toHaveAttribute("data-hero", "drost");
          const dragSource = page.locator(".muster-pick[data-hero=neme]");
          if (mobile) {
            const center = async (locator) => {
              const rect = await locator.boundingBox();
              return {
                x: Math.round(rect.x + rect.width / 2),
                y: Math.round(rect.y + rect.height / 2),
              };
            };
            const cdp = await page.context().newCDPSession(page),
              from = await center(dragSource),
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
          } else await dragSource.dragTo(slot(3));
          await expect(slot(3)).toHaveAttribute("data-hero", "neme");
          await page.getByLabel("Фильтр по роли").selectOption("Поддержка");
          await expect(reserve).toBeVisible();
          await expect(
            page.locator(".muster-pick[data-hero=orra]"),
          ).toHaveCount(0);
        }
        await use(page.locator("#action"));
      });
    }
    await page.waitForURL("**/#battle");
    await page.goBack();
    await expect(page.locator('[data-slot="2"]')).toHaveAttribute(
      "data-hero",
      "drost",
    );
    await use(page.getByRole("link", { name: /Лагерь/ }));
    await page.waitForURL("**/#camp");
    expect(errors).toEqual([]);
  });
}
