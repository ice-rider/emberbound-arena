import {
  shoalHeroes,
  type Hero,
  type Roster,
} from "../../entities/party/index.js";
import { enter, readMap, ownerChanged } from "../../features/campaign/index.js";
import {
  preview,
  redeem,
  journal,
  definitive,
  explain,
  RecruitFailure,
  type Offer,
  type Order,
  type Intent,
  type Receipt,
} from "../../features/recruitment/index.js";
import { el, button, link, percent, tickets } from "./elements.js";
import { loadFrames } from "../../entities/hero-art/index.js";
import { renderCrew, renderHero } from "./register.js";
export async function mountCollection(
  host: HTMLElement,
  base: Roster,
  art: { portrait: (id: string) => string; sprite: (id: string) => string },
  signal: AbortSignal,
  redraw: () => void,
) {
  if (!document.getElementById("collection-css")) {
    const css = el("link");
    css.id = "collection-css";
    css.rel = "stylesheet";
    css.href = "./collection.css";
    document.head.append(css);
  }
  const owner = await enter(),
    book = journal(owner);
  const [first, roster, recruits, extraArt] = await Promise.all([
    preview(owner),
    readMap(owner),
    shoalHeroes(),
    loadFrames("shoal-v1"),
  ]);
  if (signal.aborted) return;
  const filters = { school: "", role: "" };
  let offer: Offer = first,
    levels = new Map(roster.heroes.map((h) => [h.heroId, h.level])),
    busy = false,
    note = "",
    last: Receipt | undefined,
    view: "roster" | "recruit" = book.read() ? "recruit" : "roster",
    selectedHero: Hero | undefined,
    opening = false;
  const heroes = [...base.heroes, ...recruits],
    hero = (id: string) => {
      const h = heroes.find((h) => h.heroId === id);
      if (!h) throw Error("Герой не найден в каталоге");
      return h;
    };
  const frames = (h: Hero) =>
    recruits.some((r) => r.heroId === h.heroId) ? extraArt : art;
  const selectedId = new URLSearchParams(location.hash.split("?")[1]).get(
    "hero",
  );
  if (selectedId && levels.has(selectedId) && !book.read())
    selectedHero = heroes.find((h) => h.heroId === selectedId);
  const screen = el("section");
  screen.className = "crew-register";
  host.replaceChildren(screen);
  function showOwnerChange() {
    if (signal.aborted) return;
    screen.replaceChildren(
      el("h1", "Профиль сменился"),
      el("p", "Старое действие остаётся у прежнего профиля."),
      button("Открыть мой профиль", redraw),
    );
  }
  function ownedFailure(e: unknown) {
    return (
      ownerChanged(e) ||
      (e instanceof RecruitFailure &&
        (e.code === "profile_changed" || e.status === 401))
    );
  }
  async function refresh() {
    const [v, m] = await Promise.all([preview(owner), readMap(owner)]);
    offer = v;
    levels = new Map(m.heroes.map((h) => [h.heroId, h.level]));
  }
  async function send(p: Order) {
    if (busy || signal.aborted) return;
    if (!book.matches(p)) {
      redraw();
      return;
    }
    busy = true;
    note = "Ждём квитанцию…";
    render();
    try {
      const r = await redeem(p);
      if (signal.aborted) return;
      if (!book.clear(p)) {
        redraw();
        return;
      }
      last = r;
      note = "";
      try {
        await refresh();
      } catch (e) {
        if (ownedFailure(e)) {
          showOwnerChange();
          return;
        }
        if (!signal.aborted) {
          screen.replaceChildren(
            el("h1", "Набор подтверждён"),
            el("p", outcome(r)),
            button("Обновить коллекцию", redraw),
          );
        }
        return;
      }
    } catch (e) {
      if (ownedFailure(e)) {
        showOwnerChange();
        return;
      }
      if (definitive(e)) {
        if (signal.aborted) return;
        if (!book.clear(p)) {
          redraw();
          return;
        }
        try {
          await refresh();
        } catch {
          if (!signal.aborted)
            screen.replaceChildren(
              el("h1", "Предложение изменилось"),
              button("Обновить условия", redraw),
            );
          return;
        }
      }
      note = explain(e);
    } finally {
      busy = false;
    }
    if (!signal.aborted) render();
  }
  function outcome(r: Receipt) {
    return (
      (r.outcome === "new"
        ? "Новый герой: " + hero(r.heroId).name + " · уровень 1"
        : "Повтор: " + hero(r.heroId).name + " · +1 личная копия") +
      ". Списано: " +
      tickets(r.ticketsSpent) +
      ". По квитанции осталось: " +
      tickets(r.tickets) +
      "."
    );
  }
  function confirm(i: Intent) {
    const cost = i.mode === "draw" ? offer.drawCost : offer.choiceCost;
    const quote = offer.quote;
    const box = el("dialog"),
      title = el(
        "h2",
        i.mode === "draw"
          ? "Случайный набор"
          : "Позвать: " + hero(i.heroId).name,
      );
    title.id = "crew-confirm";
    box.className = "crew-confirm";
    box.setAttribute("aria-labelledby", title.id);
    const back = button("Назад", () => box.close());
    box.append(
      title,
      el(
        "p",
        i.mode === "draw"
          ? "Шанс нового героя: " +
              percent(offer.newBp) +
              ". Повтор даёт личную копию."
          : "Один выбранный герой гарантирован.",
      ),
      el(
        "p",
        "Стоимость: " +
          tickets(cost) +
          ". До подтверждения ничего не списывается.",
      ),
      back,
      button("Подтвердить за " + tickets(cost), () => {
        if (!box.open || signal.aborted || busy) return;
        box.close();
        try {
          const p = book.begin(quote, i);
          void send(p);
        } catch {
          note = "Не удалось записать подтверждение. Билеты не отправлены.";
          render();
        }
      }),
    );
    box.addEventListener("close", () => box.remove(), { once: true });
    signal.addEventListener("abort", () => box.remove(), { once: true });
    screen.append(box);
    box.showModal();
    back.focus();
  }
  async function upgrade(h: Hero) {
    if (opening || signal.aborted) return;
    opening = true;
    try {
      if ((await enter()) !== owner) {
        showOwnerChange();
        return;
      }
      const { openHeroUpgrade } =
        await import("../../features/hero-upgrade/index.js");
      const portraitStyle = frames(h).portrait(h.heroId);
      if (signal.aborted) return;
      const close = openHeroUpgrade({
        hero: h,
        profileId: owner,
        portraitStyle,
        onChanged(q) {
          levels.set(q.heroId, q.level);
          render();
        },
        onEarnCoins() {
          location.hash = "campaign";
        },
        onOwnerChanged: showOwnerChange,
      });
      signal.addEventListener("abort", close, { once: true });
    } catch {
      if (!signal.aborted) {
        note = "Не удалось открыть улучшение.";
        render();
      }
    } finally {
      opening = false;
    }
  }
  function render() {
    const pending = book.read();
    screen.replaceChildren();
    const head = el("header");
    const h1 = el("h1", "Герои");
    h1.id = "screen-title";
    h1.tabIndex = -1;
    const count = el("span", levels.size + " / " + heroes.length);
    count.className = "crew-count";
    head.append(h1, count, link("К боевому строю", "#formation"));
    screen.append(head);
    const tabs = el("div");
    tabs.className = "crew-tabs";
    for (const [key, label] of [
      ["roster", "Коллекция"],
      ["recruit", "Призыв"],
    ] as const) {
      const tab = button(label, () => {
        view = key;
        selectedHero = undefined;
        render();
        screen.scrollTop = 0;
      });
      tab.setAttribute("aria-pressed", String(view === key));
      tabs.append(tab);
    }
    screen.append(tabs);
    if (view === "roster") {
      if (note) screen.append(el("p", note));
      if (selectedHero) {
        const h = selectedHero;
        renderHero(
          screen,
          h,
          levels.get(h.heroId)!,
          () => {
            selectedHero = undefined;
            render();
          },
          () => void upgrade(h),
        );
      } else {
        const roster = el("div");
        roster.className = "crew-roster";
        renderCrew(
          roster,
          levels,
          hero,
          (h) => frames(h).portrait(h.heroId),
          filters,
          (h) => {
            selectedHero = h;
            render();
          },
        );
        screen.append(roster);
        const footer = el("div");
        footer.className = "crew-actions";
        footer.append(
          button("Призвать героя · " + tickets(offer.tickets), () => {
            view = "recruit";
            render();
          }),
        );
        screen.append(footer);
      }
      return;
    }
    const recruit = el("div");
    recruit.className = "crew-recruit";
    screen.append(recruit);
    recruit.append(el("h2", "Призыв у причала"));
    const odds = el(
      "p",
      tickets(offer.tickets) +
        (offer.choiceRequired
          ? " · гарантия нового героя 100%"
          : " · шанс нового героя: " + percent(offer.newBp)),
    );
    odds.className = "crew-odds";
    recruit.append(odds);
    const state = el(
      "p",
      offer.choiceRequired
        ? "Гарантия активна: выбери нового героя за " +
            tickets(offer.choiceCost) +
            "."
        : offer.selectable.length
          ? "Повторы подряд: " + offer.misses + "/2 → выбор за 1 билет."
          : "Все герои собраны. Повтор даёт личную копию.",
    );
    recruit.append(state);
    if (last) {
      const r = el("p", outcome(last));
      r.className = "crew-receipt";
      r.setAttribute("role", "status");
      recruit.append(r);
    }
    if (note) {
      const msg = el("p", note);
      msg.setAttribute("role", "status");
      recruit.append(msg);
    }
    if (pending)
      recruit.append(
        button(
          busy ? "Получаем квитанцию…" : "Повторить подтверждение",
          () => void send(pending),
          busy,
        ),
      );
    const arrivals = el("div");
    arrivals.className = "crew-arrivals";
    for (const e of offer.entries) {
      const h = hero(e.heroId),
        fig = el("figure"),
        img = el("img");
      img.src = "./art/battle/shoal-v1/" + h.heroId + ".webp";
      img.alt = "";
      img.width = 384;
      img.height = 384;
      const cap = el("figcaption");
      cap.append(
        el("strong", h.name),
        el(
          "span",
          (offer.choiceRequired ? "Обычный набор: " : "") +
            percent(e.bp) +
            " · " +
            (e.owned ? "личных копий: " + e.copies : "ещё не в коллекции"),
        ),
      );
      if (offer.selectable.includes(h.heroId)) {
        const choose = button(
          "Выбрать за " + tickets(offer.choiceCost),
          () =>
            confirm({
              poolVersion: offer.poolVersion,
              mode: "choose",
              heroId: h.heroId,
            }),
          !!pending || busy || offer.tickets < offer.choiceCost,
        );
        choose.setAttribute(
          "aria-label",
          "Выбрать за " + tickets(offer.choiceCost) + ": " + h.name,
        );
        cap.append(choose);
      }
      fig.append(img, cap);
      arrivals.append(fig);
    }
    recruit.append(arrivals);
    const actions = el("div");
    actions.className = "crew-actions";
    if (!offer.choiceRequired)
      actions.append(
        button(
          "Случайный набор · " + tickets(offer.drawCost),
          () => confirm({ mode: "draw", poolVersion: offer.poolVersion }),
          !!pending || busy || offer.tickets < offer.drawCost,
        ),
      );
    if (!offer.tickets)
      actions.append(
        el("small", "Первый проход узла: +1 билет."),
        link("В поход за билетом", "#campaign"),
      );
    recruit.append(actions);
  }
  render();
}
