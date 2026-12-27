import { requireElement } from "../shared/element.js";
import { readRoute } from "../shared/routes.js";
import { camp } from "../pages/camp/index.js";
import { battle } from "../pages/battle/index.js";
import { formation } from "../pages/formation/index.js";
import { createFormation } from "../features/formation/index.js";
import { renderEntry, renderParty } from "../widgets/atlas/index.js";

const entries = { camp, battle, formation };
const squad = createFormation();
const stage = requireElement<HTMLElement>(document, "#stage");
const announcer = document.createElement("div");
announcer.className = "sr";
announcer.setAttribute("role", "status");
document.body.append(announcer);

function draw(focusHeading: boolean) {
  const route = readRoute(location.hash);
  renderEntry(stage, entries[route], squad.members());
  for (const link of document.querySelectorAll<HTMLAnchorElement>("nav a")) {
    if (link.getAttribute("href") === "#" + route)
      link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  document.title = entries[route].title + " · Emberbound";
  if (focusHeading)
    document.querySelector<HTMLElement>("#screen-title")?.focus();
  requireElement<HTMLButtonElement>(stage, "#action").addEventListener(
    "click",
    () => {
      if (route === "formation") {
        squad.advance();
        renderParty(stage, squad.members());
        const leader = squad.members()[0];
        if (leader)
          announcer.textContent = "Теперь ведёт отряд: " + leader.name;
      } else location.hash = route === "camp" ? "battle" : "formation";
    },
  );
}
requireElement<HTMLAnchorElement>(document, ".skip").addEventListener(
  "click",
  (event) => {
    event.preventDefault();
    document.querySelector<HTMLElement>("#screen-title")?.focus();
  },
);
window.addEventListener("hashchange", () => draw(true));
draw(false);
