import { requireElement } from "../shared/element.js";
import { readRoute } from "../shared/routes.js";
import { camp, renderCamp } from "../pages/camp/index.js";
import { battle, launchBattleWithResult } from "../pages/battle/index.js";
import { formation, renderFormation } from "../pages/formation/index.js";
import { getPartySession } from "../features/formation/index.js";
import { loadFrames } from "../entities/hero-art/index.js";

const entries = { camp, battle, formation };
const stage = requireElement<HTMLElement>(document, "#stage");
const announcer = document.createElement("div");
announcer.className = "sr";
announcer.setAttribute("role", "status");
document.body.append(announcer);
let generation = 0;
let art: ReturnType<typeof loadFrames> | undefined;
let controller: AbortController | undefined;
let mountedBattle:
  Awaited<ReturnType<typeof launchBattleWithResult>> | undefined;
async function draw(focusHeading: boolean) {
  const version = ++generation,
    route = readRoute(location.hash);
  controller?.abort();
  mountedBattle?.dispose();
  mountedBattle = undefined;
  controller = new AbortController();
  const { signal } = controller;
  for (const link of document.querySelectorAll<HTMLAnchorElement>("nav a")) {
    if (link.getAttribute("href") === "#" + route)
      link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  document.title = entries[route].title + " · Emberbound";
  document.body.dataset.route = route;
  if (route !== "battle") {
    stage.textContent = "Собираем отряд…";
    try {
      const [state, frames] = await Promise.all([
        getPartySession(),
        (art ??= loadFrames()),
      ]);
      if (version !== generation) return;
      if (route === "camp")
        renderCamp(stage, state.squad, state.catalog, frames);
      else
        renderFormation(
          stage,
          state.squad,
          state.catalog,
          frames,
          (message) => {
            announcer.textContent = message;
          },
        );
    } catch {
      art = undefined;
      if (version !== generation) return;
      errorScreen("Каталог недоступен");
    }
  } else {
    stage.innerHTML =
      '<section class="eb-loading"><h1 id="screen-title" tabindex="-1">Отряд выходит на поле…</h1></section>';
    try {
      const { catalog, squad } = await getPartySession();
      signal.throwIfAborted();
      const encounter = squad.encounter();
      const nextEncounter =
        catalog.encounters[catalog.encounters.indexOf(encounter) + 1];
      const next = await launchBattleWithResult(
        stage,
        { encounterId: encounter.encounterId, formation: squad.payload() },
        {
          signal,
          arenaName: encounter.name,
          ...(nextEncounter
            ? {
                nextEncounter() {
                  squad.selectEncounter(nextEncounter.encounterId);
                  location.hash = "camp";
                },
              }
            : {}),
          formation() {
            location.hash = "formation";
          },
          skillNames: Object.fromEntries(
            catalog.heroes.map((h) => [h.signature.id, h.signature.display]),
          ),
          heroNames: Object.fromEntries(
            catalog.heroes.map((h) => [h.heroId, h.name]),
          ),
        },
      );
      if (signal.aborted) {
        next.dispose();
        return;
      }
      mountedBattle = next;
      const title = stage.querySelector<HTMLHeadingElement>("h1")!;
      title.id = "screen-title";
      title.tabIndex = -1;
    } catch (error) {
      if (signal.aborted) return;
      errorScreen(error instanceof Error ? error.message : "Бой недоступен");
    }
  }
  if (focusHeading) stage.querySelector<HTMLElement>("#screen-title")?.focus();
}
function errorScreen(message: string) {
  stage.innerHTML =
    '<section class="eb-loading" role="alert"><h1 id="screen-title" tabindex="-1">Не удалось загрузить</h1><p></p><button id="action" type="button">Повторить попытку</button></section>';
  stage.querySelector("p")!.textContent = message;
  stage
    .querySelector("button")!
    .addEventListener("click", () => void draw(true));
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
