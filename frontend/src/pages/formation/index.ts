import {
  groups,
  roles,
  schools,
  type Hero,
  type Roster,
} from "../../entities/party/index.js";
import type { Formation } from "../../features/formation/index.js";
import type { AtlasEntry } from "../../shared/page.js";
export const formation: AtlasEntry = {
  chapter: "Отряд",
  title: "Боевой строй",
  location: "Эхо водосброса",
  description: "Два места впереди, три в тылу.",
  action: "В бой",
  scene: "formation",
};
const slotNames = ["Фронт I", "Фронт II", "Тыл I", "Тыл II", "Тыл III"];
export interface ArtFrames {
  sprite: (id: string) => string;
  portrait: (id: string) => string;
}
function node<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  cls: string,
  txt?: string,
) {
  const el = document.createElement(tag);
  el.className = cls;
  if (txt !== undefined) el.textContent = txt;
  return el;
}
export function renderFormation(
  host: HTMLElement,
  squad: Formation,
  catalog: Roster,
  art: ArtFrames,
  announce: (message: string) => void,
  options: {
    campaign?: boolean;
    levels?: Record<string, number>;
    defenders?: readonly { slot: number; heroId: string }[];
    encounterName?: string;
    onHero?: (hero: Hero, art: ArtFrames) => void;
  } = {},
) {
  const heroes = options.levels
    ? catalog.heroes.filter((h) => Object.hasOwn(options.levels!, h.heroId))
    : catalog.heroes;
  let chosen: string | null = null,
    current =
      heroes.find((h) => h.heroId === squad.members()[1]?.heroId) ?? heroes[0]!,
    filter = "";
  host.innerHTML =
    '<section class="muster" aria-labelledby="screen-title"><div class="muster-head"><div><select class="muster-encounter" aria-label="Столкновение"></select><h1 id="screen-title" tabindex="-1">Боевой строй</h1></div><div class="muster-count"><strong>5<span> / 5</span></strong><small>В СТРОЮ</small></div></div><div class="muster-grid"><div class="muster-field"><div class="muster-ranks" aria-hidden="true"><span>СОЮЗНИКИ</span><strong>VS</strong><span>ПРОТИВНИКИ</span></div><div class="muster-lines" aria-hidden="true"></div><div class="muster-slots" role="group" aria-label="Пять позиций отряда"></div><div class="muster-enemies" role="group" aria-label="Пять противников"></div></div><div class="muster-controls"><div class="muster-detail"></div><div class="muster-library"><div class="muster-library-head"><h2>Герои</h2><button class="muster-reset" aria-label="Сбросить строй" type="button">Сбросить строй</button><select aria-label="Фильтр по роли"><option value="">Все роли</option></select></div><div class="muster-bench" role="group" aria-label="Каталог героев"></div></div><p class="muster-hint"></p><button id="action" type="button" class="muster-action">В бой <span aria-hidden="true">→</span></button></div></div></section>';
  const slots = host.querySelector<HTMLElement>(".muster-slots")!,
    bench = host.querySelector<HTMLElement>(".muster-bench")!,
    detail = host.querySelector<HTMLElement>(".muster-detail")!,
    hint = host.querySelector<HTMLElement>(".muster-hint")!,
    select = host.querySelector<HTMLSelectElement>(
      '[aria-label="Фильтр по роли"]',
    )!,
    encounter = host.querySelector<HTMLSelectElement>(".muster-encounter")!;
  for (const entry of catalog.encounters) {
    const opt = node("option", "", entry.name);
    opt.value = entry.encounterId;
    opt.selected = entry.encounterId === squad.encounter().encounterId;
    encounter.append(opt);
  }
  function reset() {
    squad.reset(encounter.value);
    current = squad.members()[1]!;
    chosen = null;
    filter = "";
    select.querySelector("option")!.selected = true;
    update();
    announce(
      "Исходный строй восстановлен для боя «" + squad.encounter().name + "».",
    );
  }
  encounter.addEventListener("change", reset);
  host.querySelector(".muster-reset")!.addEventListener("click", reset);
  for (const category of new Set(
    heroes.map((h) => groups[h.role]).filter((s): s is string => !!s),
  )) {
    const opt = node("option", "", category);
    opt.value = category;
    select.append(opt);
  }
  function visual(hero: Hero, kind: "sprite" | "portrait") {
    const img = node("span", "muster-" + kind);
    img.setAttribute("aria-hidden", "true");
    img.style.cssText = art[kind](hero.heroId);
    return img;
  }
  function update() {
    const focus =
      document.activeElement instanceof HTMLElement
        ? document.activeElement.dataset.focus
        : undefined;
    const members = squad.members();
    slots.replaceChildren();
    bench.replaceChildren();
    const defenders = options.defenders ?? squad.encounter().defenders;
    const enemyField = host.querySelector<HTMLElement>(".muster-enemies")!;
    enemyField.replaceChildren();
    for (const entry of defenders) {
      const hero = catalog.heroes.find((h) => h.heroId === entry.heroId);
      if (!hero) continue;
      const f = node("div", "muster-enemy");
      f.dataset.enemySlot = String(entry.slot - 1);
      f.setAttribute("role", "img");
      f.setAttribute("aria-label", hero.name + ", противник");
      f.append(visual(hero, "sprite"), node("span", "muster-badge", hero.name));
      enemyField.append(f);
    }
    members.forEach((hero, i) => {
      const b = node("button", "muster-unit");
      b.type = "button";
      b.dataset.slot = String(i);
      b.dataset.hero = hero.heroId;
      b.dataset.focus = "s" + i;
      b.draggable = true;
      b.setAttribute(
        "aria-label",
        slotNames[i] + ": " + hero.name + ", " + roles[hero.role],
      );
      b.setAttribute("aria-pressed", String(chosen === hero.heroId));
      b.append(
        visual(hero, "sprite"),
        node(
          "span",
          "muster-badge",
          hero.name +
            (options.levels?.[hero.heroId]
              ? " · " + options.levels[hero.heroId]
              : ""),
        ),
      );
      slots.append(b);
    });
    for (const hero of heroes) {
      if (filter && groups[hero.role] !== filter) continue;
      const b = node("button", "muster-pick");
      b.type = "button";
      b.dataset.hero = hero.heroId;
      b.dataset.focus = "h" + hero.heroId;
      b.draggable = true;
      const deployed = members.some((h) => h.heroId === hero.heroId);
      b.setAttribute("aria-pressed", String(chosen === hero.heroId));
      b.setAttribute(
        "aria-label",
        hero.name +
          ", " +
          roles[hero.role] +
          (deployed ? ", в строю" : ", резерв"),
      );
      b.append(
        visual(hero, "portrait"),
        node("span", "muster-name", hero.name),
        ...(options.levels?.[hero.heroId]
          ? [node("span", "muster-level", "Ур. " + options.levels[hero.heroId])]
          : []),
      );
      if (deployed) {
        const tick = node("span", "muster-check", "✓");
        tick.setAttribute("aria-hidden", "true");
        b.append(tick);
      }
      bench.append(b);
    }
    detail.replaceChildren();
    const info = node("div", "muster-info");
    info.append(
      node("small", "", schools[current.school] + " · " + roles[current.role]),
      node("h2", "", current.name),
      node("p", "", current.signature.display),
    );
    const stats = node("div", "muster-stat");
    stats.dataset.hero = current.heroId;
    stats.append(
      node("small", "", options.campaign ? "УРОВЕНЬ" : "ЗДОРОВЬЕ"),
      node(
        "strong",
        "",
        options.campaign
          ? String(options.levels?.[current.heroId] ?? "—")
          : current.baseStats.hp + " HP",
      ),
    );
    detail.append(visual(current, "portrait"), info, stats);
    if (options.onHero) {
      const level = node("button", "muster-growth", "Развитие");
      level.type = "button";
      level.onclick = () => options.onHero?.(current, art);
      detail.append(level);
      const gear = node("a", "muster-equipment", "Снаряжение");
      gear.href = "#equipment?hero=" + encodeURIComponent(current.heroId);
      info.append(gear);
    }
    hint.textContent = chosen
      ? "Выбери позицию на поле для героя «" + current.name + "»."
      : "Выбери героя, затем позицию. Двое из строя поменяются местами.";
    if (focus)
      host
        .querySelector<HTMLElement>('[data-focus="' + focus + '"]')
        ?.focus({ preventScroll: true });
  }
  function deploy(id: string, slot: number) {
    const before = squad.members()[slot];
    const changed = squad.deploy(id, slot);
    current = heroes.find((h) => h.heroId === id) ?? current;
    chosen = null;
    update();
    if (changed)
      announce(
        current.name +
          " занимает позицию " +
          slotNames[slot] +
          ". Предыдущий герой: " +
          before?.name +
          ".",
      );
  }
  function selectHero(id: string) {
    current = heroes.find((h) => h.heroId === id) ?? current;
    chosen = chosen === id ? null : id;
    update();
    announce(hint.textContent ?? "");
  }
  const editor = host.querySelector<HTMLElement>(".muster")!;
  // Native HTML dragging covers a mouse. Touch uses the same atomic operation after a deliberate drag.
  let touch: { id: string; x: number; y: number; pointer: number } | undefined,
    suppressClick = false;
  editor.addEventListener("pointerdown", (e) => {
    suppressClick = false;
    if (e.pointerType !== "touch") return;
    const id = (e.target as Element).closest<HTMLElement>("[data-hero]")
      ?.dataset.hero;
    if (id) touch = { id, x: e.clientX, y: e.clientY, pointer: e.pointerId };
  });
  editor.addEventListener("pointercancel", () => {
    touch = undefined;
  });
  editor.addEventListener("pointerup", (e) => {
    const start = touch;
    touch = undefined;
    if (
      !start ||
      e.pointerId !== start.pointer ||
      Math.hypot(e.clientX - start.x, e.clientY - start.y) < 12
    )
      return;
    suppressClick = true;
    const dest = document
      .elementFromPoint(e.clientX, e.clientY)
      ?.closest<HTMLElement>("[data-slot]");
    if (dest && slots.contains(dest))
      requestAnimationFrame(() => deploy(start.id, Number(dest.dataset.slot)));
  });
  editor.addEventListener("click", (e) => {
    if (suppressClick) {
      suppressClick = false;
      return;
    }
    const target = (e.target as Element).closest<HTMLElement>("[data-hero]");
    if (!target?.dataset.hero) return;
    const slot = target.dataset.slot;
    if (slot !== undefined && chosen !== null) deploy(chosen, Number(slot));
    else selectHero(target.dataset.hero);
  });
  editor.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      chosen = null;
      update();
      announce("Выбор отменён");
    }
  });
  editor.addEventListener("dragstart", (e) => {
    const id = (e.target as Element).closest<HTMLElement>("[data-hero]")
      ?.dataset.hero;
    if (id && e.dataTransfer) {
      e.dataTransfer.setData("application/x-emberbound-hero", id);
      e.dataTransfer.effectAllowed = "move";
    }
  });
  slots.addEventListener("dragover", (e) => {
    if (e.dataTransfer?.types.includes("application/x-emberbound-hero"))
      e.preventDefault();
  });
  slots.addEventListener("drop", (e) => {
    const id = e.dataTransfer?.getData("application/x-emberbound-hero");
    const target = (e.target as Element).closest<HTMLElement>("[data-slot]");
    if (id && target) {
      e.preventDefault();
      deploy(id, Number(target.dataset.slot));
    }
  });
  select.addEventListener("change", () => {
    filter = select.value;
    update();
  });
  const action = host.querySelector<HTMLButtonElement>("#action")!;
  if (options.campaign) {
    encounter.hidden = true;
    if (options.encounterName)
      host.querySelector("h1")!.textContent = options.encounterName;
    action.textContent = "Вернуться к походу →";
  }
  const enterBattle = () => {
    if (options.campaign) {
      location.hash = "campaign";
      return;
    }
    location.hash = "battle";
  };
  action.addEventListener("click", enterBattle);
  // Mobile Chromium may suppress the compatibility click immediately after dragging.
  // Leave native click intact for keyboards and assistive technology.
  action.addEventListener(
    "touchend",
    (event) => {
      const point = event.changedTouches[0];
      if (
        !point ||
        !action.contains(
          document.elementFromPoint(point.clientX, point.clientY),
        )
      )
        return;
      event.preventDefault();
      enterBattle();
    },
    { passive: false },
  );
  update();
}
