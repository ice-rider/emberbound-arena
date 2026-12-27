// Product acceptance journeys. The QA package supplies the runner and reporter;
// no browser-testing dependencies are shipped with the client.
export function registerNavigationJourney({ test, expect, AxeBuilder }) {
  test("camp, battle and formation round trip", async ({ page }, info) => {
    const mobile = info.project.name === "portrait";
    const viewport = page.viewportSize();
    const errors = [];
    page.on("pageerror", (error) => errors.push(error.message));
    await page.route("**/*", (route) =>
      new URL(route.request().url()).origin === "http://127.0.0.1:4189"
        ? route.continue()
        : route.abort(),
    );
    const response = await page.goto("/");
    expect(response.status()).toBe(200);
    await expect(page.getByRole("main")).toBeVisible();

    for (const [index, screen] of ["camp", "battle", "formation"].entries()) {
      await test.step(screen, async () => {
        await expect(page.locator('nav [aria-current="page"]')).toHaveAttribute(
          "href",
          "#" + screen,
        );
        await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
        await page.locator(".plate img").evaluate((image) => image.decode());
        const layout = await page.evaluate(() => ({
          width: document.documentElement.scrollWidth,
          actionBottom: document
            .querySelector("#action")
            .getBoundingClientRect().bottom,
          navBottom: document.querySelector("nav").getBoundingClientRect()
            .bottom,
          motion: getComputedStyle(document.querySelector(".leaf"))
            .animationName,
          targets: [...document.querySelectorAll("nav a, button")].map(
            (e) => e.getBoundingClientRect().height,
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
        const action = page.getByRole("button");
        if (mobile) {
          await action.tap();
        } else {
          if (index === 0) {
            await page.keyboard.press("Tab");
            await expect(page.locator(":focus")).toHaveClass("skip");
            await page.keyboard.press("Enter");
          }
          await page.keyboard.press("Tab");
          await expect(action).toBeFocused();
          expect(
            await action.evaluate(
              (el) =>
                el.matches(":focus-visible") &&
                getComputedStyle(el).outlineStyle !== "none",
            ),
          ).toBe(true);
          await page.keyboard.press("Enter");
        }
        if (index < 2)
          await page.waitForURL("**/#" + ["battle", "formation"][index]);
      });
    }
    await expect(page.getByRole("status")).toContainText("Ольв");
    await page.goBack();
    await expect(page.locator('nav [aria-current="page"]')).toHaveAttribute(
      "href",
      "#battle",
    );
    const home = page.getByRole("link", { name: /Лагерь/ });
    if (mobile) await home.tap();
    else {
      await page.keyboard.press("Tab");
      await page.keyboard.press("Tab");
      await expect(home).toBeFocused();
      expect(await home.evaluate((el) => el.matches(":focus-visible"))).toBe(
        true,
      );
      await page.keyboard.press("Enter");
    }
    await page.waitForURL("**/#camp");
    expect(errors).toEqual([]);
  });
}
