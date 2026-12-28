import { Replay, type BattleResult } from "../../engine/battle/replay.js";
import { readBattleResult } from "../../engine/battle/read-result.js";
import { loadArt } from "./assets.js";
import { paintBattle, fighterPlace } from "./paint.js";

export interface StageOptions {
  fixture?: boolean;
  onFinish?: (result: BattleResult) => void;
  arenaName?: string;
  /** Optional names from the exact versioned catalog used by the server. */
  heroNames?: Readonly<Record<string, string>>;
  signal?: AbortSignal;
}
export interface Battlefield {
  dispose(): void;
  restart(): void;
  readonly replay: Replay;
}
/** Mount after a verified server result has arrived. Caller owns aborting navigation. */
export async function mountBattlefield(
  host: HTMLElement,
  raw: unknown,
  assetFolder: URL,
  options: StageOptions = {},
): Promise<Battlefield> {
  const result = readBattleResult(raw);
  const replay = new Replay(result);
  const css = new URL("../../battlefield.css", import.meta.url).href;
  if (
    ![
      ...document.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]'),
    ].some((l) => l.href === css)
  ) {
    const sheet = document.createElement("link");
    sheet.rel = "stylesheet";
    sheet.href = css;
    document.head.append(sheet);
  }
  const art = await loadArt(
    assetFolder,
    [...replay.units.values()].map((f) => f.heroId),
  );
  options.signal?.throwIfAborted();
  for (const f of replay.units.values())
    if (!Object.hasOwn(art.manifest.heroes, f.heroId))
      throw Error("Нет графики героя: " + f.heroId);
  const screen = document.createElement("section");
  screen.className = "eb-arena";
  screen.setAttribute("aria-label", "Поле боя");
  screen.innerHTML = `<canvas role="img" tabindex="0" aria-label="Поле боя. Касание или стрелки выбирают бойца. Escape снимает выбор."></canvas><header class="eb-arena-heading"><span class="eb-kicker"></span><h1></h1><div class="eb-armies"><span data-army="attacker"></span><i>◆</i><span data-army="defender"></span></div><span class="eb-inspect" aria-live="off"></span></header>
  <div class="eb-transport"><output></output><div class="eb-timeline"><i></i></div><div class="eb-controls"><button type="button" data-do="pause">Пауза</button><button type="button" data-do="speed" aria-label="Скорость воспроизведения 1×">1×</button><button type="button" data-do="restart">Сначала</button></div><strong role="status" aria-live="polite"></strong></div>`;
  function el<T extends Element = HTMLElement>(s: string) {
    return screen.querySelector<T>(s)!;
  }
  el(".eb-kicker").textContent = options.fixture
    ? "ТЕСТОВАЯ ЗАПИСЬ · НЕ ОНЛАЙН-БОЙ"
    : "EMBERBOUND  /  ВЫЛАЗКА";
  el("h1").textContent = options.arenaName ?? "Пепельный брод";
  const canvas = el<HTMLCanvasElement>("canvas"),
    ctx = canvas.getContext("2d", { alpha: false });
  if (!ctx) throw Error("Этот браузер не поддерживает Canvas 2D");
  const button = el<HTMLButtonElement>('[data-do="pause"]'),
    speedButton = el<HTMLButtonElement>('[data-do="speed"]');
  const status = el("strong"),
    clock = el("output"),
    meter = el(".eb-timeline i");
  const allies = el('[data-army="attacker"]'),
    enemies = el('[data-army="defender"]');
  let ended = false,
    paused = false,
    speed = 1,
    request = 0,
    previous: number | null = null,
    disposed = false,
    w = 1,
    h = 1,
    lastCursor = -1,
    lastSecond = -1;
  const time = (ms: number) =>
    Math.floor(ms / 60000) +
    ":" +
    String(Math.floor(ms / 1000) % 60).padStart(2, "0");
  let selected: string | undefined;
  const inspect = el(".eb-inspect");
  function paint() {
    paintBattle(ctx!, w, h, replay, art, selected);
    const unit = selected ? replay.units.get(selected) : undefined;
    inspect.textContent = unit
      ? (options.heroNames?.[unit.heroId] ?? unit.heroId) +
        " · HP " +
        unit.hp +
        "/" +
        unit.maxHp +
        " · энергия " +
        unit.energy +
        "/" +
        unit.maxEnergy +
        (replay.effects.get(unit.fighterId)?.shield
          ? " · щит " + replay.effects.get(unit.fighterId)!.shield
          : "") +
        (replay.effects.get(unit.fighterId)?.control ? " · контроль" : "")
      : "";
    if (lastCursor !== replay.cursor) {
      const active = [...replay.units.values()].filter(
        (f) => !replay.defeated.has(f.fighterId),
      );
      allies.textContent =
        "Союзники  " + active.filter((f) => f.side === "attacker").length;
      enemies.textContent =
        active.filter((f) => f.side === "defender").length + "  Противники";
      lastCursor = replay.cursor;
    }
    const sec = Math.floor(replay.time / 1000);
    if (sec !== lastSecond) {
      clock.textContent = time(replay.time) + " / " + time(replay.duration);
      lastSecond = sec;
    }
    meter.style.transform =
      "scaleX(" + (replay.duration ? replay.time / replay.duration : 1) + ")";
  }
  function frame(now: number) {
    request = 0;
    if (disposed || document.hidden || paused) return;
    if (previous !== null) replay.seek(replay.time + (now - previous) * speed);
    previous = now;
    paint();
    if (replay.finished && !ended) {
      ended = true;
      button.disabled = true;
      status.textContent = {
        attacker_win: "Победа отряда",
        defender_win: "Отряд отступил",
        draw: "Ничья",
      }[result.outcome];
      options.onFinish?.(result);
    } else queue();
  }
  function queue() {
    if (!request && !disposed && !ended && !paused && !document.hidden)
      request = requestAnimationFrame(frame);
  }
  function stopFrame() {
    if (request) cancelAnimationFrame(request);
    request = 0;
    previous = null;
  }
  function restart() {
    stopFrame();
    replay.reset();
    ended = paused = false;
    button.disabled = false;
    button.textContent = "Пауза";
    status.textContent = "";
    lastCursor = -1;
    paint();
    queue();
  }
  function resize() {
    const rect = screen.getBoundingClientRect();
    w = Math.max(1, rect.width);
    h = Math.max(1, rect.height);
    const dpr = Math.min(window.devicePixelRatio || 1, 2);
    canvas.width = Math.round(w * dpr);
    canvas.height = Math.round(h * dpr);
    ctx!.setTransform(canvas.width / w, 0, 0, canvas.height / h, 0, 0);
    paint();
  }
  canvas.addEventListener("pointerdown", (e) => {
    const rect = canvas.getBoundingClientRect(),
      x = e.clientX - rect.left,
      y = e.clientY - rect.top;
    const match = [...replay.units.values()]
      .map((f) => ({ f, p: fighterPlace(f, w, h, replay) }))
      .filter(
        ({ p }) =>
          Math.abs(p.x - x) < p.size * 0.4 && y > p.y - p.size && y <= p.y + 4,
      )
      .sort(
        (a, b) =>
          Math.hypot(a.p.x - x, a.p.y - a.p.size * 0.45 - y) -
          Math.hypot(b.p.x - x, b.p.y - b.p.size * 0.45 - y),
      )[0];
    selected = match?.f.fighterId;
    paint();
  });
  canvas.onkeydown = (e) => {
    if (!["ArrowLeft", "ArrowRight", "Escape"].includes(e.key)) return;
    e.preventDefault();
    const ids = [...replay.units.keys()];
    const idx = selected ? ids.indexOf(selected) : -1;
    selected =
      e.key === "Escape"
        ? undefined
        : ids[
            (idx + (e.key === "ArrowLeft" ? -1 : 1) + ids.length) % ids.length
          ];
    paint();
    if (selected)
      canvas.setAttribute("aria-label", inspect.textContent ?? "Поле боя");
    else canvas.setAttribute("aria-label", "Поле боя. Стрелки выбирают бойца.");
  };
  button.onclick = () => {
    paused = !paused;
    button.textContent = paused ? "Продолжить" : "Пауза";
    stopFrame();
    queue();
  };
  speedButton.onclick = () => {
    speed = speed === 1 ? 2 : 1;
    previous = null;
    speedButton.textContent = speed + "×";
    speedButton.setAttribute(
      "aria-label",
      "Скорость воспроизведения " + speed + "×",
    );
  };
  el<HTMLButtonElement>('[data-do="restart"]').onclick = restart;
  const visibility = () => {
    stopFrame();
    queue();
  };
  document.addEventListener("visibilitychange", visibility);
  host.replaceChildren(screen);
  const observer = new ResizeObserver(resize);
  observer.observe(screen);
  resize();
  queue();
  return {
    replay,
    restart,
    dispose() {
      disposed = true;
      stopFrame();
      observer.disconnect();
      document.removeEventListener("visibilitychange", visibility);
      screen.remove();
    },
  };
}
