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
const src = "./art/campaign-terrain.svg";
const NS = "http://www.w3.org/2000/svg";

let lastNode = "";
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
    notice = "";
  function failLoad(e: unknown) {
    invalid = true;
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
    zone.innerHTML =
      '<header class="exp-title"><small>EMBERBOUND  /  ПОХОДНАЯ КАРТА</small><h1 id="screen-title" tabindex="-1"></h1></header><div class="exp-layout"><div class="exp-chart"><div class="exp-switch" role="group" aria-label="Главы кампании"></div><div class="exp-terrain" role="group" aria-label="Узлы маршрута"></div><div class="exp-legend">◇ Закрыто　◆ Доступно　✓ Пройдено</div></div><div class="exp-side"><section class="exp-post"><small class="exp-counter"></small><h2></h2><p class="exp-tell"></p><div class="exp-enemies"></div><p class="exp-prize"></p><button class="exp-fight" type="button"></button><a class="exp-return" href="#formation">Изменить строй ›</a></section><p class="exp-wallet"></p><section class="exp-chest"><div class="exp-chest-icon" aria-hidden="true">▰</div><div><small>СУНДУК ДОЗОРА</small><h2></h2><p></p><progress></progress></div><button type="button"></button></section><p class="exp-notice" role="status"></p><details class="exp-history"><summary>Квитанции этой вкладки</summary><ol></ol></details></div></div>';
    const q = <T extends HTMLElement = HTMLElement>(s: string) =>
      zone.querySelector<T>(s)!;
    q("h1").textContent = chap.name;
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
    terrain.style.backgroundImage = 'url("' + src + '")';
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
        v.name + " · " + labels[v.status],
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
    q(".exp-chest h2").textContent = chest.coins + " мон.";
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
    const collect = q<HTMLButtonElement>(".exp-chest button");
    collect.textContent = "Забрать";
    collect.disabled = busy || !!book.pending || chest.coins === "0";
    collect.onclick = () =>
      void run(book.start({ kind: "claim", key: crypto.randomUUID() }));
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
