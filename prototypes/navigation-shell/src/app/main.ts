import { readRoute } from "../shared/routes.js";
import { camp } from "../pages/camp/index.js";
import { battle } from "../pages/battle/index.js";
import { formation } from "../pages/formation/index.js";
import { createFormation } from "../features/formation/model.js";
import { renderEntry, renderParty } from "../widgets/atlas/index.js";

const entries = { camp, battle, formation };
const squad = createFormation();
const stage = document.querySelector<HTMLElement>("#stage")!;
const announcer = document.createElement("div");
announcer.className = "sr";
announcer.setAttribute("role", "status");
document.body.append(announcer);

function draw(focusHeading: boolean) {
  const route = readRoute(location.hash);
  renderEntry(stage, entries[route], squad.members());
  for (const link of document.querySelectorAll<HTMLAnchorElement>("nav a")) {
    if (link.hash === "#" + route) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  document.title = entries[route].title + " · Emberbound";
  if (focusHeading) document.querySelector<HTMLElement>("#screen-title")?.focus();
  stage.querySelector("#action")!.addEventListener("click", () => {
    if (route === "formation") {
      squad.advance();
      renderParty(stage, squad.members());
      announcer.textContent = "Теперь ведёт отряд: " + squad.members()[0].name;
    } else location.hash = route === "camp" ? "battle" : "formation";
  });
}
document.querySelector<HTMLAnchorElement>(".skip")!.addEventListener("click", (event) => {
  event.preventDefault();
  document.querySelector<HTMLElement>("#screen-title")?.focus();
});
window.addEventListener("hashchange", () => draw(true));
draw(false);
