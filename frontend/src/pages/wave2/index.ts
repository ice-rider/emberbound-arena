import {
  fetchRoster,
  shoalHeroes,
  type Hero,
} from "../../entities/party/index.js";
import { loadFrames } from "../../entities/hero-art/index.js";
import { deployHero } from "../../engine/squad.js";
import { readBattleResult } from "../../engine/battle/read-result.js";
import { simulateWave2 } from "../../shared/api/battle.js";
import {
  mountBattlefield,
  type Battlefield,
} from "../../widgets/battlefield/index.js";
import { showDebrief } from "../../widgets/battle-result/index.js";
type Pack = "v1" | "shoal-v1" | "vault-v1" | "frontier-v1";
const packs: readonly [Pack, string][] = [
  ["v1", "Дозор"],
  ["shoal-v1", "Отмель"],
  ["vault-v1", "Своды"],
  ["frontier-v1", "Рубеж"],
];
const catalogVersion = "roster.v1-shoal.v1-wave2.v1";
type State = {
  catalog: Map<string, Hero>;
  byPack: Map<Pack, readonly Hero[]>;
  attackers: readonly string[];
  defenders: readonly string[];
};
let state: State | undefined;
const frames = new Map<Pack, Awaited<ReturnType<typeof loadFrames>>>();
async function getState(signal: AbortSignal): Promise<State> {
  if (state) return state;
  const [base, shoal, ext] = await Promise.all([
    fetchRoster(),
    shoalHeroes(),
    fetch("./content/wave2.json", { signal }).then(async (r) => {
      if (!r.ok) throw Error("Ростер недоступен");
      return r.json() as Promise<{
        catalogVersion: string;
        heroes: Hero[];
        packages: Record<string, string[]>;
      }>;
    }),
  ]);
  signal.throwIfAborted();
  const catalog = new Map(
    [...base.heroes, ...shoal, ...ext.heroes].map((h) => [h.heroId, h]),
  );
  if (ext.catalogVersion !== catalogVersion || catalog.size !== 20)
    throw Error("Несовместимый ростер");
  const byPack = new Map<Pack, readonly Hero[]>([
    ["v1", base.heroes],
    ["shoal-v1", shoal],
  ]);
  for (const pack of ["vault-v1", "frontier-v1"] as const) {
    const ids = ext.packages[pack];
    if (!ids?.length || ids.some((id) => !catalog.has(id)))
      throw Error("Неполный набор " + pack);
    byPack.set(
      pack,
      ids.map((id) => catalog.get(id)!),
    );
  }
  const e = base.encounters[0]!;
  state = {
    catalog,
    byPack,
    attackers: e.baseline.map((h) => h.heroId),
    defenders: e.defenders.map((h) => h.heroId),
  };
  return state;
}
async function artFor(pack: Pack, signal: AbortSignal) {
  if (frames.has(pack)) return frames.get(pack)!;
  const art = await loadFrames(pack);
  signal.throwIfAborted();
  frames.set(pack, art);
  return art;
}
export async function renderWave2(
  host: HTMLElement,
  battle: boolean,
  signal: AbortSignal,
): Promise<Battlefield | undefined> {
  host.textContent = "Загружаем учебный плац…";
  const s = await getState(signal);
  signal.throwIfAborted();
  if (battle) {
    const slots = (ids: readonly string[]) =>
      ids.map((heroId, i) => ({ slot: i + 1, heroId }));
    const r = readBattleResult(
      await simulateWave2(
        { attackers: slots(s.attackers), defenders: slots(s.defenders) },
        signal,
      ),
    );
    if (r.catalogVersion !== catalogVersion)
      throw Error("Сервер вернул другую версию ростера");
    let close: (() => void) | undefined;
    const opts = {
      signal,
      training: true,
      arenaName: "Учебный плац · 20 героев",
      heroNames: Object.fromEntries(
        [...s.catalog.values()].map((h) => [h.heroId, h.name]),
      ),
      skillNames: Object.fromEntries(
        [...s.catalog.values()].map((h) => [
          h.signature.id,
          h.signature.display,
        ]),
      ),
    };
    const field = await mountBattlefield(
      host,
      r,
      new URL("../../art/battle/v1/", import.meta.url),
      {
        ...opts,
        onFinish(result) {
          close = showDebrief(host, result, {
            ...opts,
            formation() {
              location.hash = "formation";
            },
            replay() {
              field.restart();
            },
          });
        },
      },
    );
    return {
      replay: field.replay,
      restart() {
        close?.();
        field.restart();
      },
      dispose() {
        close?.();
        field.dispose();
      },
    };
  }
  const css = new URL("../../wave2.css", import.meta.url).href;
  if (![...document.styleSheets].some((x) => x.href === css)) {
    const l = document.createElement("link");
    l.rel = "stylesheet";
    l.href = css;
    document.head.append(l);
  }
  const root = document.createElement("section");
  root.className = "wave2";
  root.innerHTML = `<header><small>УЧЕБНЫЙ ПЛАЦ · БЕЗ НАГРАД</small><h1 id="screen-title" tabindex="-1">Двадцать героев</h1><p>Все герои доступны только на учениях. Коллекция и прогресс не изменяются.</p></header><div class="w2-teams"></div><div class="w2-tabs" role="group" aria-label="Наборы героев"></div><div class="w2-roster"></div><p class="w2-status" role="status"></p><button class="w2-start" type="button">В бой 5 × 5</button>`;
  host.replaceChildren(root);
  let team: "attackers" | "defenders" = "attackers",
    slot = 0,
    pack: Pack = "v1",
    generation = 0;
  const q = (sel: string) => root.querySelector<HTMLElement>(sel)!;
  const button = (label: string) => {
    const b = document.createElement("button");
    b.type = "button";
    b.setAttribute("aria-label", label);
    return b;
  };
  const card = (id: string) => {
    const face = document.createElement("span");
    face.className = "w2-face";
    const from = packs.find(([p]) =>
      s.byPack.get(p)!.some((h) => h.heroId === id),
    )?.[0];
    const art = from && frames.get(from);
    if (art) face.style.cssText = art.portrait(id);
    const name = document.createElement("b");
    name.textContent = s.catalog.get(id)!.name;
    return [face, name];
  };
  function drawTeams() {
    const active = document.activeElement;
    const restore =
      active instanceof HTMLButtonElement && active.dataset.team !== undefined
        ? [active.dataset.team, active.dataset.slot]
        : undefined;
    q(".w2-teams").replaceChildren();
    for (const side of ["attackers", "defenders"] as const) {
      const section = document.createElement("section"),
        label = document.createElement("h2");
      label.textContent = side === "attackers" ? "▪ Союзники" : "◆ Противники";
      section.append(label);
      for (const [i, id] of s[side].entries()) {
        const b = button(
          label.textContent +
            ", место " +
            (i + 1) +
            ": " +
            s.catalog.get(id)!.name,
        );
        b.title = s.catalog.get(id)!.name;
        b.dataset.team = side;
        b.dataset.slot = String(i);
        b.dataset.hero = id;
        b.setAttribute("aria-pressed", String(team === side && slot === i));
        b.append(...card(id));
        b.onclick = () => {
          team = side;
          slot = i;
          drawTeams();
        };
        section.append(b);
      }
      q(".w2-teams").append(section);
    }
    const selected = s[team][slot];
    for (const b of q(".w2-roster").querySelectorAll<HTMLButtonElement>(
      "[data-hero]",
    ))
      b.setAttribute("aria-pressed", String(b.dataset.hero === selected));
    if (restore)
      q(".w2-teams")
        .querySelector<HTMLButtonElement>(
          '[data-team="' + restore[0] + '"][data-slot="' + restore[1] + '"]',
        )
        ?.focus({ preventScroll: true });
  }
  async function drawRoster() {
    const rev = ++generation,
      list = q(".w2-roster");
    list.textContent = "Открываем набор…";
    try {
      await artFor(pack, signal);
      if (signal.aborted || rev !== generation) return;
      list.replaceChildren();
      for (const h of s.byPack.get(pack)!) {
        // Native accessible name is the same text displayed by the card,
        // rather than an alternative aria-label with different punctuation.
        const b = document.createElement("button");
        b.type = "button";
        b.title = h.name + " · " + h.signature.display;
        b.dataset.hero = h.heroId;
        b.append(...card(h.heroId));
        const skill = document.createElement("small");
        skill.textContent = h.signature.display;
        b.append(" ", skill);
        b.onclick = () => {
          s[team] = deployHero(
            s[team],
            new Set(s.catalog.keys()),
            h.heroId,
            slot,
          );
          q(".w2-status").textContent = h.name + " · место " + (slot + 1);
          drawTeams();
        };
        list.append(b);
      }
      drawTeams();
    } catch {
      if (!signal.aborted && rev === generation) {
        list.textContent = "Набор не загрузился.";
        const retry = button("Повторить");
        retry.textContent = "Повторить";
        retry.onclick = () => void drawRoster();
        list.append(retry);
      }
    }
  }
  for (const [id, title] of packs) {
    const b = button(title);
    b.dataset.pack = id;
    b.textContent = title;
    b.setAttribute("aria-pressed", String(id === pack));
    b.onclick = () => {
      pack = id;
      for (const tab of q(".w2-tabs").querySelectorAll("button"))
        tab.setAttribute("aria-pressed", String(tab === b));
      void drawRoster();
    };
    q(".w2-tabs").append(b);
  }
  q(".w2-start").onclick = () => {
    location.hash = "battle";
  };
  drawTeams();
  await drawRoster();
}
