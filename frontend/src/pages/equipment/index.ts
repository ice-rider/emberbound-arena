import { engraving } from "./engravings.js";
import { enter } from "../../features/campaign/index.js";
import {
  type Rules,
  type Hero,
  type Snapshot,
  type Command,
  type Envelope,
  type Def,
  read,
  post,
  current,
  record,
  settle,
  uncertain,
  Failure,
  restriction,
  compare,
  statNames,
  slotNames,
} from "../../features/equipment/index.js";
const el = <K extends keyof HTMLElementTagNameMap>(tag: K, text = "") => {
  const n = document.createElement(tag);
  n.textContent = text;
  return n;
};
const button = (text: string, cb: () => void, disabled = false) => {
  const b = el("button", text);
  b.type = "button";
  b.disabled = disabled;
  b.onclick = cb;
  return b;
};
const row = (text: string, value: string) => {
  const p = el("p");
  p.className = "eq-line";
  p.append(el("span", text), el("strong", value));
  return p;
};
const pct = (v: number) =>
  (v > 0 ? "+" : "") + (v / 100).toLocaleString("ru") + "%";
const names: Record<string, string> = {
  warden: "страж",
  weaver: "проводник",
  striker: "ударник",
};
export async function renderEquipment(stage: HTMLElement, signal: AbortSignal) {
  if (!document.getElementById("equipment-sheet")) {
    const css = el("link");
    css.id = "equipment-sheet";
    css.rel = "stylesheet";
    css.href = "./equipment.css";
    document.head.append(css);
  }
  const params = new URLSearchParams(location.hash.split("?")[1]);
  const fromCollection = params.get("from") === "collection";
  let tab: "gear" | "rank" = "gear";
  let heroId = params.get("hero") ?? "vey",
    slot = "grip",
    candidate: string | null = null;
  let notice = "",
    busy = false,
    generation = 0;
  let snapshot: Snapshot;
  let owner = "";
  let rules: Rules;
  const eq = el("section");
  eq.className = "eq-workshop";
  stage.replaceChildren(eq);
  const live = () => !signal.aborted && eq.isConnected;
  const name = (id: string) =>
    rules.heroes.find((h) => h.heroId === id)?.name ?? id;
  const def = (id: string | undefined) => rules.items.find((d) => d.id === id);
  const slotOf = (s: string) => slotNames[s] ?? s;
  const title = () => {
    const h = el("h1", "Снаряжение");
    h.id = "screen-title";
    h.tabIndex = -1;
    return h;
  };
  const back = () => {
    const a = el("a", fromCollection ? "‹ Герой" : "‹ Строй");
    a.href = fromCollection
      ? "#collection?hero=" + encodeURIComponent(heroId)
      : "#formation";
    return a;
  };
  const say = (s: string) => {
    const p = el("p", s);
    p.setAttribute("role", "status");
    return p;
  };
  function veil(reason: string) {
    if (!live()) return;
    eq.replaceChildren(
      back(),
      title(),
      say(reason),
      button("Проверить активный профиль", () => void load(true)),
    );
  }
  function pendingCard(p: Envelope) {
    if (!live()) return;
    eq.replaceChildren(
      back(),
      title(),
      say(notice || "Предыдущая операция ещё не сверена с сервером."),
      button("Проверить и повторить", () => void send(p), busy),
    );
  }
  async function load(selectOwner = false) {
    const v = ++generation;
    try {
      const confirmed = await enter();
      if (!live() || v !== generation) return;
      if (selectOwner || owner === "") owner = confirmed;
      if (confirmed !== owner) {
        veil(
          "Профиль сменился. Неподтверждённое действие осталось у прежнего профиля.",
        );
        return;
      }
      const [state, r] = await Promise.all([
        read(owner),
        rules ??
          fetch("./content/equipment-view.json").then(async (res) => {
            if (!res.ok) throw Error();
            return (await res.json()) as Rules;
          }),
      ]);
      if (!live() || v !== generation) return;
      if (state.equipmentVersion !== r.equipmentVersion) throw Error();
      snapshot = state;
      rules = r;
      const t = current(owner);
      if (t) {
        if (t.route !== "equip") tab = "rank";
        pendingCard(t);
        return;
      }
      paint();
    } catch {
      if (live() && v === generation)
        veil(
          "Не удалось проверить профиль или снаряжение. Проверь соединение и повтори загрузку.",
        );
    }
  }
  async function send(p: Envelope) {
    if (busy || !live()) return;
    busy = true;
    eq.replaceChildren(back(), title(), say("Сверяем операцию…"));
    let dispatched = false;
    try {
      if ((await enter()) !== p.owner)
        throw new Failure(409, "profile_changed");
      // Never emit another owner's POST, even when its cookie has changed between requests.
      await read(p.owner);
      if (!live()) return;
      if (JSON.stringify(current(p.owner)) !== JSON.stringify(p)) {
        busy = false;
        await load();
        return;
      }
      dispatched = true;
      await post(p);
      await settle(p);
      notice = "Операция подтверждена сервером.";
    } catch (e) {
      if (dispatched && !uncertain(e)) {
        await settle(p);
        notice =
          e instanceof Failure && e.status === 412
            ? "Предложение изменилось. Сравни ещё раз перед подтверждением."
            : "Сервер отклонил действие. Проверь свежие условия.";
      } else {
        notice =
          "Связь прервалась. Исходная операция сохранена без повторного списания.";
        busy = false;
        if (
          e instanceof Failure &&
          (e.status === 401 || e.code === "profile_changed")
        )
          veil(
            "Профиль изменился или сессия истекла. Действие сохранено для прежнего профиля.",
          );
        else pendingCard(p);
        return;
      }
    } finally {
      busy = false;
    }
    if (live()) await load();
  }
  async function choose(c: Command) {
    if (busy || !live()) return;
    busy = true;
    try {
      const p = await record(owner, c);
      busy = false;
      if (live()) await send(p);
    } catch {
      busy = false;
      notice =
        "Не удалось безопасно сохранить действие. Списание не выполнялось.";
      if (live()) await load();
    }
  }
  function confirm(question: string, lines: HTMLElement[], c: Command) {
    const section = el("section");
    section.className = "eq-confirm";
    section.setAttribute("aria-label", "Подтверждение");
    section.append(
      el("h2", question),
      ...lines,
      button("Подтвердить", () => void choose(c)),
      button("Отмена", () => {
        notice = "Отменено. Ресурсы не потрачены.";
        paint();
      }),
    );
    eq.replaceChildren(back(), title(), section);
    section.querySelector<HTMLButtonElement>("button:last-of-type")?.focus();
  }
  const mats = (h: Hero) => {
    const n = h.next!;
    return [
      row(
        "Единственный расход",
        n.copiesRequired + " × личная копия: " + name(h.heroId),
      ),
      row(
        "Остаток копий",
        n.remainingCopies === null ? "Не хватает" : String(n.remainingCopies),
      ),
      row("Условие · уровень", h.level + " / " + n.minLevel),
      row("Ранг", n.fromRank + " → " + n.toRank),
      row(
        "Новые слоты",
        n.openedSlots
          .filter(
            (s) =>
              !rules.ranks
                .find((r) => r.rank === h.rank)
                ?.openedSlots.includes(s),
          )
          .map(slotOf)
          .join(", ") || "Нет новых слотов",
      ),
    ];
  };
  function paint() {
    if (!live()) return;
    const h =
      snapshot.heroes.find((x) => x.heroId === heroId) ?? snapshot.heroes[0];
    if (!h) {
      veil("У профиля пока нет героев.");
      return;
    }
    heroId = h.heroId;
    const active = h.items.find((i) => i.slot === slot);
    const old = def(active?.definitionId);
    const header = el("header");
    header.append(back(), title(), el("small", "МАСТЕРСКАЯ"));
    const select = el("select");
    select.setAttribute("aria-label", "Герой");
    for (const a of snapshot.heroes) {
      const opt = el("option", name(a.heroId));
      opt.value = a.heroId;
      select.append(opt);
    }
    select.value = heroId;
    select.onchange = () => {
      heroId = select.value;
      candidate = null;
      notice = "";
      paint();
    };
    const hero = el("div");
    hero.className = "eq-hero";
    hero.append(select, el("span", "Уровень " + h.level + " · Ранг " + h.rank));
    const character = el("div");
    character.className = "eq-character";
    const art = el("img");
    art.alt = "";
    art.src = "./art/hero-detail/" + encodeURIComponent(heroId) + ".webp";
    art.decoding = "async";
    character.append(art);
    const tabs = el("div");
    tabs.className = "eq-tabs";
    for (const [id, label] of [
      ["gear", "Предметы"],
      ["rank", "Возвышение"],
    ] as const) {
      const b = button(label, () => {
        tab = id;
        notice = "";
        paint();
      });
      b.setAttribute("aria-pressed", String(tab === id));
      tabs.append(b);
    }
    const rail = el("div");
    rail.className = "eq-slots";
    for (const s of rules.slots) {
      const b = button(slotOf(s), () => {
        slot = s;
        candidate = null;
        notice = "";
        paint();
      });
      const equipped = h.items.find((i) => i.slot === s);
      const item = def(equipped?.definitionId);
      b.prepend(engraving(item?.id ?? "slot-" + s));
      b.append(
        el(
          "small",
          item?.name ??
            (rules.ranks.find((r) => r.rank === h.rank)?.openedSlots.includes(s)
              ? "Свободно"
              : "Закрыто"),
        ),
      );
      b.setAttribute("aria-pressed", String(s === slot));
      rail.append(b);
    }
    rail.insertBefore(character, rail.children[2] ?? null);
    const items = snapshot.items.filter(
      (x) => def(x.definitionId)?.slot === slot,
    );
    const bag = el("section");
    bag.className = "eq-bag";
    bag.append(el("h2", "Походная сумка"));
    if (!items.length) {
      bag.append(
        el(
          "p",
          "Здесь пока пусто. Снаряжение выдаётся за первые победы в кампании.",
        ),
      );
      const a = el("a", "К походной карте →");
      a.href = "#campaign";
      bag.append(a);
    }
    for (const item of items) {
      const d = def(item.definitionId)!;
      const b = button(d.name, () => {
        candidate = item.instanceId;
        paint();
        const comparison = eq.querySelector<HTMLElement>(".eq-detail");
        comparison?.focus({ preventScroll: true });
        if (innerWidth < 650) comparison?.scrollIntoView({ block: "start" });
      });
      b.dataset.instance = item.instanceId;
      b.setAttribute("aria-pressed", String(candidate === item.instanceId));
      const tag =
        item.instanceId === active?.instanceId
          ? "Надето"
          : item.equippedBy
            ? "У героя " + name(item.equippedBy)
            : "В сумке";
      b.prepend(engraving(d.id));
      b.append(el("small", tag));
      bag.append(b);
    }
    const chosen = items.find((i) => i.instanceId === candidate),
      next = def(chosen?.definitionId);
    const detail = el("section");
    detail.className = "eq-detail";
    detail.tabIndex = -1;
    if (next) detail.append(engraving(next.id));
    detail.append(
      el("h2", "Сравнение · " + slotOf(slot)),
      row("Сейчас", old?.name ?? "Свободно"),
    );
    const changes = (d: Def | undefined) =>
      compare(rules, h, slot, d).map((c) =>
        row(statNames[c.stat] ?? c.stat, pct(c.before) + " → " + pct(c.after)),
      );
    if (next && chosen) {
      const why = restriction(rules, h, chosen);
      const rows = changes(next);
      detail.append(
        row("Предмет", next.name),
        row(
          "Требования",
          "Ранг " +
            next.minRank +
            " · " +
            next.classes.map((c) => names[c] ?? c).join(", "),
        ),
        row("Добыча", chosen.sourceNode.replace("stage-", "")),
        el(
          "small",
          "Предпросмотр бонусов по каталогу, с учётом пределов. Фактические боевые статы рассчитывает сервер. Меньший интервал = более частые атаки.",
        ),
        ...rows,
      );
      if (!rows.length) detail.append(el("p", "Модификаторы не меняются."));
      if (why) detail.append(el("p", why));
      const c: Command = {
        route: "equip",
        intent: {
          heroId,
          slot,
          instanceId: chosen.instanceId,
          expectedRevision: h.revision,
        },
      };
      detail.append(
        button(
          "Надеть",
          () =>
            confirm(
              "Сменить предмет?",
              [
                row("Снять", old?.name ?? "Ничего"),
                row("Надеть", next.name),
                ...changes(next),
              ],
              c,
            ),
          !!why || active?.instanceId === chosen.instanceId,
        ),
      );
    }
    if (active)
      detail.append(
        button("Снять предмет", () =>
          confirm(
            "Вернуть предмет в сумку?",
            [row("Снять", old?.name ?? ""), ...changes(undefined)],
            {
              route: "equip",
              intent: {
                heroId,
                slot,
                instanceId: null,
                expectedRevision: h.revision,
              },
            },
          ),
        ),
      );
    const rank = el("section");
    rank.className = "eq-rank";
    rank.append(
      el("small", "ВОЗВЫШЕНИЕ"),
      el("h2", "Ранг " + h.rank),
      row("Личные копии", String(h.copies)),
    );
    if (h.next) {
      const n = h.next;
      rank.append(
        ...mats(h),
        button(
          "Повысить ранг",
          () =>
            confirm("Подтвердить возвышение?", mats(h), {
              route: "ascend",
              intent: { heroId, quote: n.quote },
            }),
          !n.canConfirm,
        ),
      );
    } else rank.append(el("p", "Достигнут максимальный ранг."));
    if (
      snapshot.starterCopyChoice.available &&
      rules.starterCopyChoice.eligibleHeroIds.includes(heroId)
    )
      rank.append(
        button("Выбрать личную копию", () =>
          confirm(
            "Выбрать копию для " + name(heroId) + "?",
            [
              row("Будет потрачено", "1 право выбора за главу I"),
              row("Получишь", "1 личная копия: " + name(heroId)),
              el("p", "После подтверждения сменить героя нельзя."),
            ],
            { route: "starter-copy", intent: { heroId } },
          ),
        ),
      );
    const actions = el("div");
    actions.className = "eq-actions";
    actions.append(
      tabs,
      say(notice),
      ...(tab === "rank" ? [rank] : chosen ? [detail, bag] : [bag, detail]),
    );
    const workshop = el("div");
    workshop.className = "eq-body";
    workshop.append(rail, actions);
    eq.replaceChildren(header, hero, workshop);
  }
  await load(true);
}
