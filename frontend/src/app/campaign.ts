import { renderCamp } from "../pages/camp/index.js";
import { getPartySession } from "../features/formation/index.js";
import { loadFrames } from "../entities/hero-art/index.js";
import {
  bookForOwner,
  submitBattle,
  message,
  ownerChanged,
  readWallet,
  type BattleReceipt,
} from "../features/campaign/index.js";
import type { Battlefield } from "../widgets/battlefield/index.js";
import { nativeParty } from "./native-party.js";
let selected = "";
type Params = {
  stage: HTMLElement;
  state: Awaited<ReturnType<typeof getPartySession>>;
  frames: Awaited<ReturnType<typeof loadFrames>>;
  signal: AbortSignal;
  draw: (f: boolean) => Promise<void>;
  setBattle: (b: Battlefield) => void;
};
export async function renderNative(
  route: "camp" | "campaign" | "battle",
  params: Params,
) {
  const { stage, signal, draw, setBattle } = params;
  const { owner, map, state, frames } = await nativeParty(
    params.state,
    params.frames,
    signal,
  );
  const heroNames = Object.fromEntries(
    state.catalog.heroes.map((h) => [h.heroId, h.name]),
  );
  const skillNames = Object.fromEntries(
    state.catalog.heroes.map((h) => [h.signature.id, h.signature.display]),
  );
  const mountReceipt = async (r: BattleReceipt, name: string) => {
    const { mountBattlefield } =
      await import("../widgets/battlefield/index.js");
    const { showDebrief } = await import("../widgets/battle-result/index.js");
    signal.throwIfAborted();
    let close: (() => void) | undefined;
    const field = await mountBattlefield(
      stage,
      r.battle,
      new URL("../art/battle/v1/", import.meta.url),
      {
        signal,
        authorize: async () => {
          await readWallet(owner);
        },
        arenaName: name,
        heroNames,
        skillNames,
        backToMap() {
          if (location.hash === "#campaign" || location.hash === "")
            void draw(true);
          else location.hash = "campaign";
        },
        onFinish(result) {
          close = showDebrief(stage, result, {
            heroNames,
            skillNames,
            arenaName: name,
            receipt: r.firstClear
              ? "Первая победа: +" + r.coinsGranted + " мон."
              : "Награда за этот бой: " + r.coinsGranted + " мон.",
            backToMap: () => {
              if (location.hash === "#campaign") void draw(true);
              else location.hash = "campaign";
            },
            formation: () => {
              location.hash = "formation";
            },
            replay: () => field.restart(),
          });
        },
      },
    );
    if (signal.aborted) {
      field.dispose();
      return;
    }
    const title = stage.querySelector("h1");
    if (title) {
      title.id = "screen-title";
      title.tabIndex = -1;
      title.focus({ preventScroll: true });
    }
    setBattle({
      replay: field.replay,
      restart: () => field.restart(),
      dispose() {
        close?.();
        field.dispose();
      },
    });
  };
  // The command is already committed and journaled; rendering is a separate
  // retryable operation. Never turn a failed image into a new battle intent.
  const onBattle = async (receipt: BattleReceipt, name: string) => {
    const mapAgain = () => {
      if (location.hash === "#campaign" || location.hash === "")
        void draw(true);
      else location.hash = "campaign";
    };
    async function renderReceipt() {
      if (signal.aborted) return;
      const panel = document.createElement("section");
      panel.className = "eb-loading";
      const heading = document.createElement("h1");
      heading.id = "screen-title";
      heading.tabIndex = -1;
      heading.textContent = "Открываем запись боя…";
      const copy = document.createElement("p");
      copy.setAttribute("role", "status");
      copy.textContent = "Загружаем поле боя.";
      panel.append(heading, copy);
      stage.replaceChildren(panel);
      try {
        // Prevent even a retry request on another owner's receipt. mountReceipt
        // also rechecks after art loading, which can span an account switch.
        await readWallet(owner);
        signal.throwIfAborted();
        await mountReceipt(receipt, name);
      } catch (e) {
        if (signal.aborted) return;
        stage.replaceChildren(panel);
        copy.setAttribute("role", "alert");
        const changed = ownerChanged(e);
        heading.textContent = changed
          ? "Профиль сменился"
          : "Запись боя сохранена";
        copy.textContent = changed
          ? message(e)
          : "Сервер уже завершил бой. Не удалось открыть запись. Новая попытка не начнёт другой бой.";
        if (!changed) {
          const retry = document.createElement("button");
          retry.type = "button";
          retry.textContent = "Повторить загрузку записи";
          retry.onclick = () => void renderReceipt();
          panel.append(retry);
        }
        const back = document.createElement("button");
        back.type = "button";
        back.textContent = changed ? "Обновить профиль" : "Вернуться к карте";
        back.onclick = mapAgain;
        panel.append(back);
        heading.focus({ preventScroll: true });
      }
    }
    await renderReceipt();
  };
  if (route !== "camp") {
    const { renderCampaign } = await import("../pages/campaign/index.js");
    if (signal.aborted) return;
    await renderCampaign(stage, {
      signal,
      initial: { book: bookForOwner(owner), map },
      refreshOwner: () => void draw(true),
      art: frames,
      heroNames,
      squad: () => state.squad.payload(),
      onBattle,
    });
    return;
  }
  const book = bookForOwner(owner);
  if (signal.aborted) return;
  const nodes = map.nodes.filter((n) => n.status !== "locked");
  const first =
    nodes.find((n) => n.id === selected) ??
    nodes.find((n) => n.status === "available") ??
    nodes[0];
  if (!first) throw Error("Нет доступного маршрута");
  const chapter = (id: string) => {
    const n = nodes.find((v) => v.id === id);
    return (
      map.chapters.find((c) => c.id === n?.chapterId)?.name.toUpperCase() ??
      "КАМПАНИЯ"
    );
  };
  renderCamp(stage, state.squad, state.catalog, frames, {
    nodes,
    chapter,
    index: nodes.indexOf(first),
    pending: !!book.pending,
    select(id) {
      selected = id;
    },
    async start(id) {
      const node = nodes.find((n) => n.id === id);
      if (!node) return;
      const action = stage.querySelector<HTMLButtonElement>("#action")!;
      action.disabled = true;
      action.textContent = "Выходим…";
      const order = book.start({
        kind: "battle",
        key: crypto.randomUUID(),
        nodeId: id,
        formation: state.squad.payload(),
      });
      if (order.kind !== "battle") {
        location.hash = "campaign";
        return;
      }
      try {
        const receipt = await submitBattle(book, order, node.name);
        if (receipt.firstClear) selected = "";
        if (!signal.aborted) await onBattle(receipt, node.name);
      } catch (e) {
        if (signal.aborted) return;
        if (ownerChanged(e)) {
          stage.replaceChildren();
          const retry = document.createElement("button");
          retry.textContent = "Обновить профиль";
          retry.onclick = () => void draw(true);
          const warning = document.createElement("p");
          warning.setAttribute("role", "alert");
          warning.textContent = message(e);
          stage.append(warning, retry);
          return;
        }
        const err = document.createElement("p");
        err.setAttribute("role", "alert");
        err.textContent = message(e);
        action.parentElement?.after(err);
        action.textContent = "К карте и квитанции";
        action.disabled = false;
        action.onclick = () => {
          location.hash = "campaign";
        };
      }
    },
  });
}
