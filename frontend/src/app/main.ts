import { requireElement } from "../shared/element.js";
import { readRoute } from "../shared/routes.js";
import { camp, renderCamp } from "../pages/camp/index.js";
import { battle, launchBattleWithResult } from "../pages/battle/index.js";
import { formation, renderFormation } from "../pages/formation/index.js";
import { getPartySession } from "../features/formation/index.js";
import { loadFrames } from "../entities/hero-art/index.js";

const entries = {
  equipment: { title: "Снаряжение" },
  camp,
  battle,
  formation,
  campaign: { title: "Походная карта" },
  collection: { title: "Судовая роль" },
};
const wave2 =
  document.documentElement.dataset.wave2 === "ready" &&
  new URLSearchParams(location.search).get("mode") === "wave2";
const training =
  wave2 ||
  document.documentElement.dataset.gameMode === "training" ||
  new URLSearchParams(location.search).get("mode") === "training";
const campNav = document.querySelector<HTMLAnchorElement>(
  'nav a[href="#battle"]',
);
if (!training && campNav) {
  campNav.href = "?mode=training#camp";
  campNav.lastChild!.textContent = "Учения";
}
if (wave2) {
  for (const a of document.querySelectorAll<HTMLAnchorElement>("nav a")) {
    if (a.hash === "#campaign" || a.hash === "#collection") a.remove();
    else if (a.hash === "#camp") {
      a.href = "?mode=training#camp";
      a.lastChild!.textContent = "Учения";
    }
  }
}
if (training) {
  document.querySelector('nav a[href="#collection"]')?.remove();
  const mapLink = document.querySelector<HTMLAnchorElement>(
    'nav a[href="#campaign"]',
  );
  if (document.documentElement.dataset.gameMode === "training")
    mapLink?.remove();
  else if (mapLink) mapLink.href = "?mode=campaign#campaign";
}
document.body.dataset.mode = training ? "training" : "campaign";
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
    route =
      !training && location.hash === "" ? "campaign" : readRoute(location.hash);
  controller?.abort();
  mountedBattle?.dispose();
  mountedBattle = undefined;
  controller = new AbortController();
  const { signal } = controller;
  for (const link of document.querySelectorAll<HTMLAnchorElement>("nav a")) {
    if (
      link.getAttribute("href") ===
      "#" + (route === "equipment" ? "collection" : route)
    )
      link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  }
  document.title = entries[route].title + " · Emberbound";
  document.body.dataset.route = route;
  if (wave2) {
    try {
      const { renderWave2 } = await import("../pages/wave2/index.js");
      if (signal.aborted) return;
      const field = await renderWave2(stage, route === "battle", signal);
      if (field) {
        if (signal.aborted) field.dispose();
        else mountedBattle = field;
      }
    } catch (e) {
      if (!signal.aborted)
        errorScreen(e instanceof Error ? e.message : "Учения недоступны");
    }
    if (focusHeading && !signal.aborted)
      stage.querySelector<HTMLElement>("#screen-title")?.focus();
    return;
  }
  if (route === "equipment") {
    if (training) {
      stage.innerHTML =
        '<section class="eb-loading"><h1 id="screen-title" tabindex="-1">Снаряжение недоступно на учениях</h1><a href="#camp">В лагерь</a></section>';
      if (focusHeading)
        stage.querySelector<HTMLElement>("#screen-title")?.focus();
      return;
    }
    stage.textContent = "Открываем мастерскую…";
    try {
      const { renderEquipment } = await import("../pages/equipment/index.js");
      if (!signal.aborted) await renderEquipment(stage, signal);
    } catch {
      if (!signal.aborted) errorScreen("Снаряжение недоступно.");
    }
    if (focusHeading && !signal.aborted)
      stage.querySelector<HTMLElement>("#screen-title")?.focus();
    return;
  }
  if (route !== "battle" || !training) {
    stage.textContent = "Собираем отряд…";
    try {
      const [state, frames] = await Promise.all([
        getPartySession(),
        (art ??= loadFrames()),
      ]);
      if (version !== generation) return;
      if (route === "collection") {
        if (training) {
          stage.innerHTML =
            '<section class="eb-loading"><h1 id="screen-title" tabindex="-1">Коллекция недоступна на учениях</h1><a href="#camp">В лагерь</a></section>';
        } else {
          const { mountCollection } =
            await import("../pages/collection/index.js");
          if (!signal.aborted)
            await mountCollection(
              stage,
              state.catalog,
              frames,
              signal,
              () => void draw(true),
            );
        }
      } else if (
        !training &&
        (route === "camp" || route === "campaign" || route === "battle")
      ) {
        const { renderNative } = await import("./campaign.js");
        if (signal.aborted) return;
        await renderNative(route, {
          stage,
          state,
          frames,
          signal,
          draw,
          setBattle(b) {
            mountedBattle = b;
          },
        });
      } else if (route === "campaign") {
        stage.innerHTML =
          '<section class="eb-loading"><h1 id="screen-title" tabindex="-1">Учебный лагерь</h1><p>В этом режиме кампании, кошелька и наград нет.</p><a href="#camp">В лагерь</a></section>';
      } else if (route === "camp") {
        renderCamp(stage, state.squad, state.catalog, frames);
        if (document.documentElement.dataset.wave2 === "ready") {
          const a = document.createElement("a");
          a.href = "?mode=wave2#formation";
          a.textContent = "20 героев";
          a.setAttribute("aria-label", "Учебный плац: 20 героев");
          stage.querySelector(".squadhead")?.prepend(a);
        }
      } else if (!training && route === "formation") {
        const { nativeFormation } = await import("./formation-native.js");
        if (signal.aborted) return;
        await nativeFormation(
          stage,
          state,
          frames,
          signal,
          (message) => (announcer.textContent = message),
          () => void draw(true),
        );
      } else
        renderFormation(
          stage,
          state.squad,
          state.catalog,
          frames,
          (message) => {
            announcer.textContent = message;
          },
          { campaign: !training },
        );
    } catch {
      art = undefined;
      if (version !== generation) return;
      errorScreen(
        training
          ? "Каталог недоступен"
          : "Кампания не ответила. Прогресс не изменён.",
      );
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
          training: true,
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
  if (!training) {
    const a = document.createElement("a");
    a.href = "?mode=training#camp";
    a.textContent = "В учебный лагерь без наград";
    stage.querySelector("section")?.append(a);
  }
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
