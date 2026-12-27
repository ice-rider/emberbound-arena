import { requireElement } from "../shared/element.js";
import { readRoute } from "../shared/routes.js";
import { camp } from "../pages/camp/index.js";
import { battle } from "../pages/battle/index.js";
import { formation, renderFormation } from "../pages/formation/index.js";
import { createFormation } from "../features/formation/index.js";
import { fetchRoster } from "../entities/party/index.js";
import { loadFrames } from "../entities/hero-art/index.js";
import { renderEntry } from "../widgets/atlas/index.js";
const entries = { camp, battle, formation };
const stage = requireElement<HTMLElement>(document, "#stage");
const announcer = document.createElement("div");
announcer.className = "sr";
announcer.setAttribute("role", "status");
document.body.append(announcer);
let generation = 0;
function loadSession() {
  return Promise.all([fetchRoster(), loadFrames()]).then(
    ([catalog, frames]) => ({
      catalog,
      frames,
      squad: createFormation(catalog),
    }),
  );
}
let session: ReturnType<typeof loadSession> | undefined;
async function draw(focusHeading: boolean) {
  const version = ++generation,
    route = readRoute(location.hash);
  for (const link of document.querySelectorAll<HTMLAnchorElement>("nav a")) {
    if (link.getAttribute("href") === "#" + route)
      link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  document.title = entries[route].title + " · Emberbound";
  if (route === "formation") {
    stage.textContent = "Собираем отряд…";
    try {
      const state = await (session ??= loadSession());
      if (version !== generation) return;
      renderFormation(
        stage,
        state.squad,
        state.catalog.heroes,
        state.frames,
        (message) => {
          announcer.textContent = message;
        },
      );
    } catch {
      session = undefined;
      if (version !== generation) return;
      stage.innerHTML =
        '<section><h1 id="screen-title" tabindex="-1">Каталог недоступен</h1><button id="action">Повторить загрузку</button></section>';
      stage
        .querySelector("button")!
        .addEventListener("click", () => void draw(true));
    }
  } else {
    renderEntry(stage, entries[route], []);
    stage.querySelector("#action")!.addEventListener("click", () => {
      location.hash = route === "camp" ? "battle" : "formation";
    });
  }
  if (focusHeading) stage.querySelector<HTMLElement>("#screen-title")?.focus();
}
requireElement<HTMLAnchorElement>(document, ".skip").addEventListener(
  "click",
  (event) => {
    event.preventDefault();
    stage.querySelector<HTMLElement>("#screen-title")?.focus();
  },
);
window.addEventListener("hashchange", () => void draw(true));
void draw(false);
