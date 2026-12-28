import {
  captions,
  fetchUpgrade,
  ApiFailure,
  type Attempt,
  type Quote,
} from "./quote.js";
interface HeroDetail {
  hero: { heroId: string; name: string; title: string };
  portraitStyle: string;
  onChanged: (receipt: Quote) => void;
  onEarnCoins: () => void;
}
const named = (s: string) => document.createTextNode(s);
const errorCopy: Record<string, string> = {
  stale_quote: "Предложение изменилось.",
  insufficient_coins: "Баланс изменился.",
  level_cap: "Достигнут предел уровня.",
  idempotency_conflict: "Эта операция уже использована.",
  unauthenticated: "Сессия истекла. Зайди в лагерь снова.",
  hero_not_owned: "Этого героя нет в отряде.",
  cross_site_request: "Сервер отклонил запрос.",
};
function loadStyle() {
  if (document.querySelector("link[data-hero-upgrade]")) return;
  const el = document.createElement("link");
  el.rel = "stylesheet";
  el.href = new URL("../../hero-upgrade.css", import.meta.url).href;
  el.dataset.heroUpgrade = "";
  document.head.append(el);
}
/** One deliberate press spends coins; uncertain delivery retries exactly the same command. */
export function openHeroUpgrade(options: HeroDetail) {
  loadStyle();
  const dlg = document.createElement("dialog");
  dlg.className = "forge";
  dlg.setAttribute("aria-label", "Улучшение героя");
  dlg.innerHTML =
    '<header><span class="forge-face" aria-hidden="true"></span><div><small>КУЗНИЦА ОТРЯДА</small><h2></h2><i></i></div><button type="button" class="forge-close" aria-label="Закрыть">×</button></header><main><p class="forge-level"></p><dl></dl><p class="forge-wallet"></p><p class="forge-note" role="status" aria-live="polite"></p><button class="forge-act" type="button" hidden></button><button type="button" class="forge-earn" hidden>За монетами →</button></main>';
  const get = <T extends HTMLElement>(sel: string) =>
    dlg.querySelector<T>(sel)!;
  get(".forge-face").style.cssText = options.portraitStyle;
  get("h2").textContent = options.hero.name;
  get("i").textContent = options.hero.title;
  const close = () => dlg.close(),
    act = get<HTMLButtonElement>(".forge-act"),
    earn = get<HTMLButtonElement>(".forge-earn"),
    note = get(".forge-note"),
    wallet = get(".forge-wallet"),
    level = get(".forge-level"),
    list = get("dl");
  get(".forge-close").onclick = close;
  dlg.onclose = () => dlg.remove();
  earn.onclick = () => {
    close();
    options.onEarnCoins();
  };
  let attempt: Attempt | undefined,
    current: Quote | undefined,
    busy = false;
  function show(q: Quote) {
    current = q;
    list.replaceChildren();
    const n = q.next;
    level.textContent = n
      ? "Уровень " + q.level + " → " + n.level
      : "Уровень " + q.level + " · максимум";
    for (const k of Object.keys(captions) as (keyof typeof captions)[]) {
      const dt = document.createElement("dt"),
        dd = document.createElement("dd");
      dt.textContent = captions[k];
      dd.append(named(String(q.stats[k])));
      if (n && n.stats[k] !== q.stats[k]) {
        const value = document.createElement("b");
        value.textContent = " → " + n.stats[k];
        dd.append(value);
      }
      list.append(dt, dd);
    }
    const deficit = n ? BigInt(n.cost) - BigInt(q.coins) : 0n;
    wallet.textContent =
      "Кошелёк: " +
      q.coins +
      " мон. " +
      (n ? "· Цена: " + n.cost + " мон." : "");
    act.hidden = !n;
    act.disabled = !q.canAfford;
    act.textContent =
      n && !q.canAfford
        ? "Не хватает " + deficit + " мон."
        : "Улучшить · " + (n?.cost ?? "") + " мон.";
    earn.hidden = !n || q.canAfford;
    act.onclick = () => {
      if (n && q === current && q.canAfford && !busy) {
        attempt ??= { key: crypto.randomUUID(), quote: n.quote };
        void request(true);
      }
    };
  }
  async function request(spend = false, msg = "") {
    if (busy) return;
    busy = true;
    act.disabled = true;
    earn.hidden = true;
    note.textContent = spend
      ? "Кузница принимает заказ…"
      : (msg ? msg + " " : "") + "Проверяем предложение…";
    let refresh = "";
    try {
      const q = await fetchUpgrade(
        options.hero.heroId,
        spend ? attempt : undefined,
      );
      if (spend) {
        attempt = undefined;
        // Parent refresh is independent of the already committed command.
        queueMicrotask(() => options.onChanged(q));
      }
      if (dlg.open) {
        show(q);
        note.textContent = spend ? "Готово. Уровень " + q.level + "." : msg;
      }
    } catch (e) {
      if (!dlg.open) return;
      if (spend && e instanceof ApiFailure && [409, 412].includes(e.status)) {
        attempt = undefined;
        current = undefined;
        act.hidden = true;
        refresh = errorCopy[e.code] ?? "Предложение недействительно.";
      } else if (
        e instanceof ApiFailure &&
        [400, 401, 403, 404].includes(e.status)
      ) {
        attempt = undefined;
        act.hidden = true;
        list.replaceChildren();
        wallet.textContent = "";
        level.textContent = "";
        note.textContent = errorCopy[e.code] ?? "Предложение недоступно.";
      } else {
        note.textContent = spend
          ? "Ответ не получен. Повтор не спишет монеты дважды."
          : (msg ? msg + " " : "") + "Нет связи с кузницей.";
        act.hidden = false;
        act.disabled = false;
        act.textContent = "Повторить";
        act.onclick = () => void request(spend, msg);
      }
    } finally {
      busy = false;
    }
    if (refresh && dlg.open) {
      list.replaceChildren();
      wallet.textContent = "";
      level.textContent = "";
      await request(false, refresh);
    }
  }
  document.body.append(dlg);
  dlg.showModal();
  void request();
  return close;
}
