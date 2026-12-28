import {
  groups,
  roles,
  schools,
  type Hero,
} from "../../entities/party/index.js";
import { el, button, link } from "./elements.js";
export function renderCrew(
  screen: HTMLElement,
  levels: Map<string, number>,
  hero: (id: string) => Hero,
  portrait: (h: Hero) => string,
  selected: { role: string; school: string },
  details: (h: Hero) => void,
) {
  const list = el("ul");
  list.className = "crew-list";
  const filters = el("div");
  filters.className = "crew-filters";
  const filter = (
    label: string,
    options: Map<string, string>,
    selected: string,
    change: (v: string) => void,
  ) => {
    const s = el("select");
    s.setAttribute("aria-label", label);
    const all = el("option", label);
    all.value = "";
    s.append(all);
    for (const [id, title] of options) {
      const o = el("option", title);
      o.value = id;
      s.append(o);
    }
    s.value = selected;
    s.onchange = () => {
      change(s.value);
      drawList();
    };
    return s;
  };
  const ownedHeroes = [...levels.keys()].map(hero);
  filters.append(
    filter(
      "Все школы",
      new Map(
        ownedHeroes.map((h) => [h.school, schools[h.school] ?? h.school]),
      ),
      selected.school,
      (v) => (selected.school = v),
    ),
    filter(
      "Все роли",
      new Map(
        ownedHeroes.map((h) => [
          groups[h.role] ?? h.role,
          groups[h.role] ?? h.role,
        ]),
      ),
      selected.role,
      (v) => (selected.role = v),
    ),
  );
  function drawList() {
    list.replaceChildren();
    for (const [id, level] of levels) {
      const h = hero(id);
      if (
        (selected.school && h.school !== selected.school) ||
        (selected.role && (groups[h.role] ?? h.role) !== selected.role)
      )
        continue;
      const li = el("li");
      const tile = button("", () => details(h));
      tile.className = "crew-tile";
      tile.dataset.school = h.school;
      const icon = el("span");
      icon.className = "crew-face";
      icon.style.cssText = portrait(h);
      const school = el(
        "span",
        { kiln: "◆", tide: "≋", fold: "✧" }[h.school] ?? "◇",
      );
      school.className = "crew-school";
      school.setAttribute("aria-hidden", "true");
      school.title = schools[h.school] ?? h.school;
      const lvl = el("small", "Ур. " + level);
      lvl.className = "crew-level";
      tile.append(icon, school, lvl, el("strong", h.name));
      tile.title = h.title;
      li.append(tile);
      li.dataset.crewHero = id;
      list.append(li);
    }
    if (!list.children.length) list.append(el("li", "Нет героев."));
  }
  drawList();
  screen.append(filters, list);
}

export function renderHero(
  host: HTMLElement,
  hero: Hero,
  level: number,
  back: () => void,
  upgrade: () => void,
) {
  const panel = el("section");
  panel.className = "crew-detail";
  const header = el("div");
  header.className = "crew-detail-head";
  header.append(
    button("‹ Герои", back),
    el("h2", hero.name),
    el("span", "Ур. " + level),
  );
  const portrait = el("div");
  portrait.className = "crew-character";
  const figure = el("img");
  figure.src = "./art/hero-detail/" + hero.heroId + ".webp";
  figure.alt = "";
  portrait.append(figure);
  const title = el(
    "p",
    hero.title +
      " · " +
      (schools[hero.school] ?? hero.school) +
      " · " +
      (roles[hero.role] ?? hero.role),
  );
  title.className = "crew-detail-title";
  const stats = el("dl");
  stats.className = "crew-stats";
  for (const [label, value] of [
    ["ОЗ", hero.baseStats.hp],
    ["Атака", hero.baseStats.attack],
    ["Защита", hero.baseStats.defense],
  ]) {
    const stat = el("div");
    stat.append(el("dt", String(label)), el("dd", String(value)));
    stats.append(stat);
  }
  const skill = el("div");
  skill.className = "crew-skill";
  skill.append(el("i", "✧"), el("span", hero.signature.display));
  panel.append(
    header,
    portrait,
    title,
    el("small", "Базовые характеристики"),
    stats,
    el("h3", "Умение"),
    skill,
    button("Повысить уровень", upgrade),
    link(
      "Снаряжение",
      "#equipment?hero=" + encodeURIComponent(hero.heroId) + "&from=collection",
    ),
  );
  host.append(panel);
}
