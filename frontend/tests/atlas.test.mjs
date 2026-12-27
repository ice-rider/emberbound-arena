import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { parseHTML } from "linkedom";
import { requireElement } from "../src/shared/element.ts";
import { renderEntry } from "../src/widgets/atlas/index.ts";
import { camp } from "../src/pages/camp/index.ts";

describe("atlas sheet", () => {
  let stage;
  beforeEach(() => {
    const { document } = parseHTML(
      '<html><body><main id="stage"></main></body></html>',
    );
    vi.stubGlobal("document", document);
    stage = requireElement(document, "#stage");
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });
  it("uses the scene's artwork, accessible heading and primary action", () => {
    renderEntry(stage, camp);
    expect(stage.querySelector("img").getAttribute("src")).toBe(
      "./art/camp.svg",
    );
    expect(stage.querySelector("h1").textContent).toBe(camp.title);
    expect(stage.querySelector("section").getAttribute("aria-labelledby")).toBe(
      "screen-title",
    );
    expect(stage.querySelector("button").textContent).toContain(camp.action);
  });
});
