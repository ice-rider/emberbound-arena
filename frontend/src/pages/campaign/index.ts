import {
  submitBattle,
  readMap,
  readChest,
  readWallet,
  claim,
  journal,
  message,
  ownerChanged,
  type Campaign,
  type Idle,
  type Picks,
  type Pending,
  type BattleReceipt,
} from "../../features/campaign/index.js";

type Plate = {
  sprite: (id: string) => string;
  portrait: (id: string) => string;
};
type Options = {
  initial: { book: ReturnType<typeof journal>; map: Campaign };
  refreshOwner: () => void;
  squad: () => Picks;
  art: Plate;
  heroNames: Record<string, string>;
  signal: AbortSignal;
  onBattle: (r: BattleReceipt, name: string) => Promise<void>;
};
const NS = "http://www.w3.org/2000/svg";

let lastNode = "";
export const selectedCampaignNode = () => lastNode;
const labels = { available: "Открыто", cleared: "Пройдено", locked: "Закрыто" };
function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  cls: string,
  value?: string,
) {
  const e = document.createElement(tag);
  e.className = cls;
  if (value !== undefined) e.textContent = value;
  return e;
}
function button(text: string, label: string, callback: () => void) {
  const e = el("button", "", text);
  e.type = "button";
  e.setAttribute("aria-label", label);
  e.onclick = callback;
  return e;
}
function hours(s: number) {
  const h = Math.floor(s / 3600),
    m = Math.floor((s % 3600) / 60);
  return h ? h + " ч " + m + " мин" : m + " мин";
}
function chapterNumber(i: number) {
  return ["I", "II", "III"][i] ?? String(i + 1);
}
export async function renderCampaign(host: HTMLElement, opts: Options) {
  const style = new URL("../../campaign.css", import.meta.url).href;
  if (![...document.styleSheets].some((s) => s.href === style)) {
    const l = el("link", "");
    l.rel = "stylesheet";
    l.href = style;
    document.head.append(l);
  }
  const zone = el("section", "expedition");
  host.replaceChildren(zone);
  const alive = () => !opts.signal.aborted && zone.isConnected;
  const paintLoading = () => {
    zone.innerHTML =
      '<header class="exp-title"><small>EMBERBOUND / КАМПАНИЯ</small><h1 id="screen-title" tabindex="-1">Дорога дозора</h1></header><p class="exp-notice" role="status">Разворачиваем карту…</p>';
  };
  paintLoading();
  let invalid = false;
  let firstMap: Campaign | undefined = opts.initial.map;
  let data: Campaign,
    chest: Idle,
    wallet: { coins: string },
    book: ReturnType<typeof journal>,
    selected = "",
    chapter = "",
    busy = false,
    notice = "",
    chestOpen = false,
    historyOpen = false;
  function failLoad(e: unknown) {
    invalid = true;
    chestOpen = historyOpen = false;
    if (!alive()) return;
    paintLoading();
    const n = zone.querySelector("p")!;
    n.textContent = message(e);
    const retry = button("Повторить", "Повторить загрузку", opts.refreshOwner);
    const training = el("a", "exp-return", "В учебный лагерь");
    training.href = "?mode=training#camp";
    n.append(document.createElement("br"), retry, training);
  }
  async function load() {
    try {
      invalid = false;
      notice = "";
      book = opts.initial.book;
      const [m, c, w] = await Promise.all([
        firstMap ?? readMap(book.owner),
        readChest(book.owner),
        readWallet(book.owner),
      ]);
      firstMap = undefined;
      wallet = w;
      if (!alive()) return;
      data = m;
      chest = c;
      const preferred =
        m.nodes.find((n) => n.id === lastNode) ??
        m.nodes.find((n) => n.status === "available") ??
        m.nodes[0];
      if (!preferred) throw Error("empty map");
      selected = preferred.id;
      chapter = preferred.chapterId;
      draw();
    } catch (e) {
      failLoad(e);
    }
  }
  async function run(p: Pending) {
    if (busy) return;
    busy = true;
    notice = "Ждём подтверждение сервера…";
    draw();
    try {
      if (p.kind === "claim") {
        const receipt = await claim(p);
        const text =
          "Получено: " +
          receipt.claimedCoins +
          " мон. · " +
          new Date(receipt.asOf).toLocaleTimeString("ru", {
            hour: "2-digit",
            minute: "2-digit",
          });
        book.complete(p, text);
        notice = text;
      } else {
        const name =
          data.nodes.find((n) => n.id === p.nodeId)?.name ?? p.nodeId;
        const result = await submitBattle(book, p, name);
        lastNode = result.firstClear ? "" : p.nodeId;
        if (alive()) {
          await opts.onBattle(result, name);
          return;
        }
      }
      if (!alive()) return;
      try {
        [data, chest, wallet] = await Promise.all([
          readMap(book.owner),
          readChest(book.owner),
          readWallet(book.owner),
        ]);
      } catch (e) {
        if (ownerChanged(e)) {
          failLoad(e);
          return;
        }
        notice += " · Не удалось обновить остаток.";
      }
    } catch (e) {
      book.reject(p, e);
      if (ownerChanged(e)) {
        failLoad(e);
        return;
      }
      notice = message(e);
    } finally {
      busy = false;
      if (alive() && !invalid) draw();
    }
  }
  function draw() {
    const nodes = data.nodes.filter((n) => n.chapterId === chapter),
      n = data.nodes.find((v) => v.id === selected)!;
    const chap = data.chapters.find((c) => c.id === chapter)!;
    const cap = chest.elapsedSeconds >= chest.capSeconds;
    zone.dataset.chapter = String(data.chapters.indexOf(chap) + 1);
    lastNode = selected;
    zone.innerHTML = `<header class="exp-title"><div class="exp-profile"><div class="exp-avatar" aria-hidden="true"></div><div><b>Дозор</b><span>Героев: <strong class="exp-count"></strong></span></div></div><div class="exp-wallet" role="status"></div><h1 id="screen-title" tabindex="-1"></h1></header>
      <div class="exp-layout"><div class="exp-chart"><div class="exp-terrain" role="group" aria-label="Узлы маршрута"></div><div class="exp-switch" role="group" aria-label="Главы кампании"></div><aside class="exp-rail"><button class="exp-journal" type="button"><svg viewBox="0 0 32 32" aria-hidden="true"><path d="M5 5h9l2 3 2-3h9v23h-9l-2-3-2 3H5z M16 9v16M8 11h5m-5 5h5m6-5h5m-5 5h5"/></svg>Журнал</button><a class="exp-return" href="#formation"><svg viewBox="0 0 32 32" aria-hidden="true"><path d="m4 10 5-6 5 6-5 6zm14 0 5-6 5 6-5 6zM3 23h7m6 0h7m-12 5h10"/></svg>Строй</a></aside><div class="exp-legend">◇ Закрыто · ◆ Доступно · ✓ Пройдено</div></div>
      <div class="exp-side"><section class="exp-post"><div class="exp-post-head"><small class="exp-counter"></small><h2></h2><div class="exp-enemies" aria-label="Противники"></div></div><div class="exp-patrol" aria-label="Ваш отряд в лагере"><button class="exp-field-chest" type="button" aria-label="Открыть сундук"><svg viewBox="0 0 56 48" aria-hidden="true"><path fill="#684122" d="M5 22 11 8 38 3l13 17v21l-36 5L5 35Z"/><path fill="#ca9a54" d="M5 22 16 26 51 20 38 3 11 8Z"/><path fill="#9c6230" d="M16 26v20l35-5V20Z"/><path d="M11 8 22 17l-6 9m22-23 6 14-1 25M5 22l11 4 35-6M16 26v20M30 24v10l7-1v-10Z"/><path fill="#dfb977" d="m30 25 7-1 0 9-7 1Z"/></svg></button></div><div class="exp-post-status"><p class="exp-prize"></p><p class="exp-tell"></p></div><div class="exp-actionbar"><a class="exp-return" href="#formation" aria-label="Изменить строй"><svg viewBox="0 0 32 32" aria-hidden="true"><path d="M16 3 28 8v9l-4 7-8 5-8-5-4-7V8z M16 7v17M9 13h14"/></svg>Строй</a><button type="button" class="exp-fight"></button><button type="button" class="exp-open-chest"><svg viewBox="0 0 40 36" aria-hidden="true"><path d="M5 15 9 5l20-2 7 11v17l-26 3-5-5z M5 15l6 4 25-5M11 19v15M23 17v8h6v-9M9 5l7 7 20 2"/></svg><span>Награды</span></button></div></section><p class="exp-notice" role="status"></p></div></div>
      <dialog class="exp-rewards" aria-labelledby="exp-rewards-title"><section class="exp-chest"><button class="exp-close" type="button" aria-label="Закрыть награды">×</button><h2 id="exp-rewards-title">Награды дозора</h2><div><strong class="exp-timer"></strong><p></p><progress></progress></div><div class="exp-reward-coin"><svg viewBox="0 0 48 48" aria-hidden="true"><circle cx="24" cy="24" r="18"/><circle cx="24" cy="24" r="13"/><path d="M24 13v22m-8-17 8-7 8 7m-16 12 8 7 8-7"/></svg><h2></h2></div><button class="exp-collect" type="button"></button></section></dialog>
      <dialog class="exp-ledger" aria-label="Квитанции этой вкладки"><section class="exp-history"><button class="exp-close" type="button" aria-label="Закрыть журнал">×</button><h2>Квитанции этой вкладки</h2><ol></ol></section></dialog>`;
    const q = <T extends HTMLElement = HTMLElement>(s: string) =>
      zone.querySelector<T>(s)!;
    q("h1").textContent = chap.name;
    q(".exp-count").textContent = String(data.heroes.length);
    const avatar = opts.squad()[0]?.heroId;
    if (avatar) q(".exp-avatar").style.cssText = opts.art.portrait(avatar);
    for (const hero of opts.squad()) {
      const figure = el("i", "exp-patrol-unit");
      figure.style.cssText = opts.art.sprite(hero.heroId);
      figure.setAttribute("role", "img");
      figure.setAttribute(
        "aria-label",
        opts.heroNames[hero.heroId] ?? hero.heroId,
      );
      q(".exp-patrol").insertBefore(figure, q(".exp-field-chest"));
    }
    function dialog(
      selector: string,
      open: boolean,
      set: (v: boolean) => void,
    ) {
      const d = q<HTMLDialogElement>(selector);
      d.addEventListener("close", () => set(false));
      d.querySelector<HTMLButtonElement>(".exp-close")!.onclick = () =>
        d.close();
      if (open) d.showModal();
      return d;
    }
    const rewards = dialog(".exp-rewards", chestOpen, (v) => (chestOpen = v));
    const ledger = dialog(".exp-ledger", historyOpen, (v) => (historyOpen = v));
    for (const trigger of zone.querySelectorAll<HTMLButtonElement>(
      ".exp-open-chest,.exp-field-chest",
    ))
      trigger.onclick = () => {
        chestOpen = true;
        rewards.showModal();
      };
    q<HTMLButtonElement>(".exp-journal").onclick = () => {
      historyOpen = true;
      ledger.showModal();
    };
    for (const [i, c] of data.chapters.entries()) {
      const b = button(
        "Глава " + chapterNumber(i),
        "Глава " + chapterNumber(i) + ": " + c.name,
        () => {
          chapter = c.id;
          selected = (data.nodes.find(
            (v) => v.chapterId === c.id && v.status === "available",
          ) ?? data.nodes.find((v) => v.chapterId === c.id))!.id;
          draw();
        },
      );
      b.setAttribute("aria-pressed", String(chapter === c.id));
      q(".exp-switch").append(b);
    }
    const terrain = q(".exp-terrain");
    const svg = document.createElementNS(NS, "svg");
    svg.setAttribute("viewBox", "0 0 100 100");
    svg.setAttribute("preserveAspectRatio", "none");
    svg.setAttribute("aria-hidden", "true");
    terrain.append(svg);
    for (const v of nodes)
      for (const prev of v.requiresAll ?? []) {
        const from = nodes.find((x) => x.id === prev);
        if (!from) continue;
        const line = document.createElementNS(NS, "path");
        const my = (from.map.y + v.map.y) / 2;
        line.setAttribute(
          "d",
          "M" +
            from.map.x +
            " " +
            from.map.y +
            " C " +
            from.map.x +
            " " +
            my +
            " " +
            v.map.x +
            " " +
            my +
            " " +
            v.map.x +
            " " +
            v.map.y,
        );
        line.classList.toggle("open", from.status === "cleared");
        svg.append(line);
      }
    for (const [i, v] of nodes.entries()) {
      const b = button(
        v.status === "cleared" ? "✓" : String(i + 1),
        (v.status === "cleared" ? "✓" : String(i + 1)) +
          " · " +
          v.name +
          " · " +
          labels[v.status],
        () => {
          selected = v.id;
          lastNode = v.id;
          draw();
          q<HTMLButtonElement>(".exp-node[aria-pressed=true]").focus({
            preventScroll: true,
          });
        },
      );
      b.className = "exp-node " + v.status;
      const portrait = el("span", "exp-node-face");
      const defender = v.defenders[0]?.heroId;
      if (defender) portrait.style.cssText = opts.art.portrait(defender);
      portrait.setAttribute("aria-hidden", "true");
      const number = el("span", "exp-node-number", b.textContent ?? "");
      b.replaceChildren(portrait, number);
      b.dataset.node = v.id;
      b.setAttribute("aria-pressed", String(v.id === selected));
      b.style.left = v.map.x + "%";
      b.style.top = v.map.y + "%";
      terrain.append(b);
    }
    q(".exp-counter").textContent =
      labels[n.status].toUpperCase() + "  /  " + n.id.replace("stage-", "");
    q(".exp-post h2").textContent = n.name;
    q(".exp-tell").textContent =
      data.archetypes.find((a) => a.id === n.archetypeId)?.tell ?? "";
    for (const hero of n.defenders) {
      const icon = el("i", "");
      icon.style.cssText = opts.art.portrait(hero.heroId);
      icon.setAttribute("role", "img");
      icon.setAttribute(
        "aria-label",
        opts.heroNames[hero.heroId] ?? hero.heroId,
      );
      q(".exp-enemies").append(icon);
    }
    q(".exp-prize").textContent =
      n.status === "locked"
        ? "Сначала: " +
          (n.requiresAll ?? [])
            .map((id) => data.nodes.find((v) => v.id === id)?.name ?? id)
            .join(", ")
        : n.status === "cleared"
          ? "Первая награда получена"
          : "Первая победа: " + n.firstClearCoins + " мон.";
    const action = q<HTMLButtonElement>(".exp-fight");
    action.textContent =
      n.status === "locked"
        ? "Путь закрыт"
        : n.status === "cleared"
          ? "Повторить бой"
          : "В бой";
    action.disabled = busy || !!book.pending || n.status === "locked";
    action.onclick = () =>
      void run(
        book.start({
          kind: "battle",
          key: crypto.randomUUID(),
          nodeId: n.id,
          formation: opts.squad(),
        }),
      );
    q(".exp-wallet").textContent = "Кошелёк: " + wallet.coins + " мон.";
    q(".exp-reward-coin h2").textContent = chest.coins + " мон.";
    q(".exp-field-chest").classList.toggle("has-reward", chest.coins !== "0");
    q(".exp-timer").textContent =
      hours(chest.elapsedSeconds) + " / " + hours(chest.capSeconds);
    q(".exp-chest p").textContent =
      (cap ? "Накопление остановлено" : "Копится") +
      " · " +
      chest.coinsPerHour +
      " мон./ч · " +
      hours(chest.elapsedSeconds) +
      " / " +
      hours(chest.capSeconds);
    const meter = q<HTMLProgressElement>("progress");
    meter.value = chest.elapsedSeconds;
    meter.max = chest.capSeconds;
    meter.setAttribute("aria-label", "Заполнение сундука");
    const collect = q<HTMLButtonElement>(".exp-collect");
    collect.textContent = "Забрать";
    collect.disabled = busy || !!book.pending || chest.coins === "0";
    collect.onclick = () => {
      chestOpen = false;
      void run(book.start({ kind: "claim", key: crypto.randomUUID() }));
    };
    const banner = q(".exp-notice");
    banner.textContent = notice;
    if (book.pending && !busy) {
      const retry = book.pending;
      banner.append(
        button(
          "Повторить подтверждение",
          "Повторить ту же операцию",
          () => void run(retry),
        ),
      );
    }
    const refresh = button(
      "Обновить",
      "Обновить показания сундука",
      async () => {
        if (busy) return;
        busy = true;
        draw();
        try {
          [chest, wallet] = await Promise.all([
            readChest(book.owner),
            readWallet(book.owner),
          ]);
        } catch (e) {
          if (ownerChanged(e)) {
            failLoad(e);
            return;
          }
          notice = message(e);
        } finally {
          busy = false;
          if (alive() && !invalid) draw();
        }
      },
    );
    refresh.disabled = busy;
    q(".exp-chest p").append(refresh);
    q(".exp-history ol").replaceChildren(
      ...(book.receipts.length
        ? book.receipts.map((r) => el("li", "", r.text))
        : [el("li", "", "Пока нет подтверждённых действий.")]),
    );
  }
  await load();
}
