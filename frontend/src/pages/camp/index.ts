import type { Formation } from "../../features/formation/index.js";
import type { Roster } from "../../entities/party/index.js";
import type { loadFrames } from "../../entities/hero-art/index.js";
export const camp = { title: "Дозор", scene: "camp" } as const;

interface Expedition {
  nodes: readonly {
    id: string;
    name: string;
    defenders: readonly { heroId: string }[];
    status: string;
  }[];
  chapter: (id: string) => string;
  select(id: string): void;
  start(id: string): void;
  pending: boolean;
  index: number;
}
export function renderCamp(
  host: HTMLElement,
  squad: Formation,
  roster: Roster,
  frames: Awaited<ReturnType<typeof loadFrames>>,
  trip?: Expedition,
) {
  host.innerHTML = `<section class="world" aria-labelledby="screen-title">
    <div class="worldsky" aria-hidden="true"></div>
    <div class="worldhead"><div class="wordmark"><i aria-hidden="true">✦</i> EMBERBOUND</div><div class="encounter"><span>УЧЕНИЯ · БЕЗ НАГРАД</span><strong></strong></div></div>
    <div class="waypoint"><small>СТОЛКНОВЕНИЕ</small><h1 id="screen-title" tabindex="-1"></h1><div class="enemy-scout" aria-label="Разведка: противники"></div></div>
    <div class="patrol" aria-label="Ваш отряд"></div>
    <div class="worldhud"><div class="squadhead"><span>ВАШ ОТРЯД</span><a href="#formation">Расстановка <b aria-hidden="true">›</b></a></div>
    <div class="partystrip"></div><div class="engage"><button type="button" class="cycle prev" aria-label="Предыдущее столкновение">‹</button><button type="button" id="action"><svg aria-hidden="true" viewBox="0 0 32 32"><use href="./art/waymarks.svg#battle"/></svg> В бой</button><button type="button" class="cycle next" aria-label="Следующее столкновение">›</button></div></div></section>`;
  const q = <T extends HTMLElement = HTMLElement>(s: string) =>
    host.querySelector<T>(s)!;
  function figure(id: string, kind: "sprite" | "portrait", role: string) {
    const hero = roster.heroes.find((h) => h.heroId === id)!;
    const el = document.createElement("span");
    el.className = role;
    el.title = hero.name;
    el.setAttribute("role", "img");
    el.setAttribute("aria-label", hero.name);
    el.style.cssText = frames[kind](id);
    return el;
  }
  function refresh() {
    const fallback = squad.encounter(),
      enc = trip?.nodes[trip.index] ?? fallback,
      idx = trip?.index ?? roster.encounters.indexOf(fallback);
    if (trip) {
      q(".encounter span").textContent = trip.chapter(
        trip.nodes[trip.index]!.id,
      );
      q(".waypoint small").textContent =
        "КАМПАНИЯ · " +
        (trip.nodes[trip.index]!.status === "cleared"
          ? "ПРОЙДЕНО"
          : "ПУТЬ ОТКРЫТ");
      if (trip.pending) q("#action").textContent = "Проверить операцию";
    }
    q("h1").textContent = enc.name;
    q(".encounter strong").textContent =
      String(idx + 1).padStart(2, "0") +
      " / " +
      String(trip?.nodes.length ?? roster.encounters.length).padStart(2, "0");
    q(".enemy-scout").replaceChildren(
      ...enc.defenders.map(({ heroId }) =>
        figure(heroId, "portrait", "scout-face"),
      ),
    );
    q(".patrol").replaceChildren(
      ...squad.members().map((h, i) => {
        const unit = figure(h.heroId, "sprite", "patrol-unit");
        unit.dataset.slotIndex = String(i);
        return unit;
      }),
    );
    q(".partystrip").replaceChildren(
      ...squad.members().map((h) => {
        const link = document.createElement("a");
        link.href = "#formation";
        link.setAttribute("aria-label", "Расстановка: " + h.name);
        const caption = document.createElement("span");
        caption.textContent = h.name;
        link.append(figure(h.heroId, "portrait", "party-face"), caption);
        return link;
      }),
    );
  }
  function cycle(step: number) {
    if (trip) {
      trip.index = (trip.index + step + trip.nodes.length) % trip.nodes.length;
      trip.select(trip.nodes[trip.index]!.id);
      refresh();
      return;
    }
    const a = roster.encounters,
      i = a.indexOf(squad.encounter());
    squad.selectEncounter(a[(i + step + a.length) % a.length]!.encounterId);
    refresh();
  }
  q(".prev").onclick = () => cycle(-1);
  q(".next").onclick = () => cycle(1);
  q("#action").onclick = () => {
    if (trip) {
      if (trip.pending) location.hash = "campaign";
      else trip.start(trip.nodes[trip.index]!.id);
      return;
    }
    location.hash = "battle";
  };
  refresh();
}
