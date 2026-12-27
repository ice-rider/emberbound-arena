import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { parseHTML } from "linkedom";
import { requireElement } from "../src/shared/element.ts";
import { renderEntry, renderParty } from "../src/widgets/atlas/index.ts";
import { camp } from "../src/pages/camp/index.ts";
import { formation } from "../src/pages/formation/index.ts";
import { startingParty } from "../src/entities/party/index.ts";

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
    renderEntry(stage, camp, startingParty);
    expect(stage.querySelector("img").getAttribute("src")).toBe(
      "./art/camp.svg",
    );
    expect(stage.querySelector("h1").textContent).toBe(camp.title);
    expect(stage.querySelector("section").getAttribute("aria-labelledby")).toBe(
      "screen-title",
    );
    expect(stage.querySelector("button").textContent).toContain(camp.action);
    expect(stage.querySelector("#roster").children.length).toBe(0);
  });
  it("replaces the full roster without interpreting scout names as markup", () => {
    renderEntry(stage, formation, startingParty);
    expect(stage.querySelectorAll("ol > li").length).toBe(3);
    renderParty(stage, [{ name: "<b>Лира</b>", role: "Разведчик" }]);
    expect(stage.querySelectorAll("li").length).toBe(1);
    expect(stage.querySelector("li").textContent).toContain("<b>Лира</b>");
    expect(stage.querySelector("li b")).toBeNull();
    renderParty(stage, []);
    expect(stage.querySelectorAll("li").length).toBe(0);
  });
  it("makes a broken mount point visible rather than silently dropping the update", () => {
    expect(() => renderParty(stage, startingParty)).toThrow(
      "Missing template element: #roster",
    );
  });
});
