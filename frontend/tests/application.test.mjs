import { readFile } from "node:fs/promises";
import { afterEach, expect, it, vi } from "vitest";
import { parseHTML } from "linkedom";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("mounts the shipped HTML, follows its primary actions, and announces the new leader", async () => {
  const html = await readFile(
    new URL("../public/index.html", import.meta.url),
    "utf8",
  );
  const { window, document } = parseHTML(html);
  const location = new URL("https://atlas.test/");
  vi.stubGlobal("document", document);
  vi.stubGlobal("window", window);
  vi.stubGlobal("location", location);
  await import("../src/app/main.ts");

  const current = () =>
    document.querySelector("nav [aria-current=page]").getAttribute("href");
  const action = () => document.querySelector("#action").click();
  // This unit DOM has no browser history. Deliver the event explicitly after each hash write;
  // the separate Playwright acceptance suite exercises real history, focus and touch behavior.
  const hashChange = () => window.dispatchEvent(new window.Event("hashchange"));
  expect(current()).toBe("#camp");
  const heading = document.querySelector("#screen-title");
  const focus = vi.spyOn(heading, "focus");
  document.querySelector(".skip").click();
  expect(focus).toHaveBeenCalledOnce();
  action();
  expect(location.hash).toBe("#battle");
  hashChange();
  expect(current()).toBe("#battle");
  action();
  expect(location.hash).toBe("#formation");
  hashChange();
  expect(current()).toBe("#formation");
  expect(document.title).toBe("Передний край · Emberbound");
  action();
  expect(document.querySelector("[role=status]").textContent).toBe(
    "Теперь ведёт отряд: Ольв",
  );
  expect(document.querySelector("#roster li").textContent).toContain("Ольв");
  location.hash = "#invalid";
  hashChange();
  expect(current()).toBe("#camp");
});
