import { readFile } from "node:fs/promises";
import { afterEach, expect, it, vi } from "vitest";
import { parseHTML } from "linkedom";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("mounts the shipped HTML, follows its primary actions, and deploys the selected reserve", async () => {
  const html = await readFile(
    new URL("../public/index.html", import.meta.url),
    "utf8",
  );
  const { window, document } = parseHTML(html);
  const location = new URL("https://atlas.test/?mode=training");
  vi.stubGlobal("document", document);
  vi.stubGlobal("window", window);
  vi.stubGlobal("location", location);
  vi.stubGlobal("HTMLElement", window.HTMLElement);
  const roster = JSON.parse(
    await readFile(
      new URL("../../content/catalog/v1/roster.json", import.meta.url),
      "utf8",
    ),
  );
  const manifest = {
    version: 1,
    heroCell: 96,
    portraitCell: 64,
    poses: { idle: 0, breathe: 1 },
    heroes: Object.fromEntries(
      roster.heroes.map((hero, row) => [hero.heroId, { row }]),
    ),
  };
  vi.stubGlobal("fetch", async (url) => ({
    ok: true,
    json: async () => (url.endsWith("manifest.json") ? manifest : roster),
  }));
  vi.stubGlobal(
    "Image",
    class {
      naturalWidth = 960;
      naturalHeight = 960;
      async decode() {}
    },
  );
  await import("../src/app/main.ts");

  const current = () =>
    document.querySelector("nav [aria-current=page]").getAttribute("href");
  const action = () => document.querySelector("#action").click();
  // This unit DOM has no browser history. Deliver the event explicitly after each hash write;
  // the separate Playwright acceptance suite exercises real history, focus and touch behavior.
  const hashChange = () => window.dispatchEvent(new window.Event("hashchange"));
  expect(current()).toBe("#camp");
  await vi.waitFor(() =>
    expect(document.querySelectorAll(".patrol-unit")).toHaveLength(5),
  );
  const heading = document.querySelector("#screen-title");
  const focus = vi.spyOn(heading, "focus");
  document.querySelector(".skip").click();
  expect(focus).toHaveBeenCalledOnce();
  action();
  expect(location.hash).toBe("#battle");
  location.hash = document.querySelector(".squadhead a").getAttribute("href");
  expect(location.hash).toBe("#formation");
  hashChange();
  expect(current()).toBe("#formation");
  expect(document.title).toBe("Боевой строй · Emberbound");
  await vi.waitFor(() =>
    expect(document.querySelectorAll("[data-slot]").length).toBe(5),
  );
  document.querySelector(".muster-pick[data-hero=drost]").click();
  document.querySelector("[data-slot='0']").click();
  expect(document.querySelector("[role=status]").textContent).toContain(
    "Дрост",
  );
  expect(document.querySelector("[data-slot='0']").dataset.hero).toBe("drost");
  action();
  expect(location.hash).toBe("#battle");
  location.hash = "#invalid";
  hashChange();
  expect(current()).toBe("#camp");
});
