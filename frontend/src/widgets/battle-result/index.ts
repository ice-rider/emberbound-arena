import { battleDebrief } from "../../engine/battle/debrief.js";
import type { BattleResult } from "../../engine/battle/replay.js";

export interface DebriefOptions {
  arenaName?: string;
  receipt?: string;
  backToMap?(): void;
  heroNames?: Readonly<Record<string, string>>;
  skillNames?: Readonly<Record<string, string>>;
  nextEncounter?(): void;
  replay(): void;
  formation(): void;
}

const timeFormat = new Intl.NumberFormat("ru", { maximumFractionDigits: 3 });
export function showDebrief(
  host: HTMLElement,
  result: BattleResult,
  options: DebriefOptions,
) {
  const sheet = new URL("../../battle-result.css", import.meta.url).href;
  if (
    ![
      ...document.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]'),
    ].some((l) => l.href === sheet)
  ) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = sheet;
    document.head.append(link);
  }
  const { fighters, remaining, loss, sources, signature, effects } =
    battleDebrief(result);
  const title = {
    attacker_win: "Победа",
    defender_win: "Поражение",
    draw: "Ничья",
  }[result.outcome];
  const clock = (tick: number) =>
    timeFormat.format((tick * result.tickMs) / 1000) + " с";
  function name(id: string) {
    const f = fighters.get(id)!;
    return (
      (options.heroNames?.[f.heroId] ?? f.heroId) +
      (f.side === "defender" ? " (враг)" : "")
    );
  }
  const dialog = document.createElement("dialog");
  dialog.className = "eb-debrief";
  dialog.dataset.outcome = result.outcome;
  dialog.setAttribute("aria-label", "Итог боя");
  const add = <K extends keyof HTMLElementTagNameMap>(
    parent: Element,
    tag: K,
    value?: string,
  ) => {
    const node = document.createElement(tag);
    if (value !== undefined) node.textContent = value;
    parent.append(node);
    return node;
  };
  add(dialog, "small", options.arenaName ?? "Итог вылазки");
  add(dialog, "h2", title);
  const subtitle =
    result.reason === "time_limit"
      ? "Время боя истекло"
      : result.outcome === "attacker_win"
        ? "Соперники выбыли"
        : result.outcome === "defender_win"
          ? "Ваш отряд выбыл"
          : "Оба отряда выбыли";
  add(dialog, "p", subtitle + " · " + clock(result.endTick));
  if (options.receipt) add(dialog, "p", options.receipt);
  add(
    dialog,
    "strong",
    "В строю: свои " + remaining.attacker + " · враги " + remaining.defender,
  );
  const breakdown = add(dialog, "details");
  add(breakdown, "summary", "Хроника столкновения");
  const list = add(breakdown, "dl");
  function entry(
    heading: string,
    tick: number | undefined,
    what: string,
    detail?: string,
  ) {
    const term = add(list, "dt", heading);
    if (tick !== undefined) add(term, "span", clock(tick));
    const body = add(list, "dd", what);
    if (detail) add(body, "span", detail);
  }
  entry(
    "Первая потеря отряда",
    loss?.tick,
    loss ? name(loss.target) : "Все союзники уцелели",
    sources.length
      ? "Урон в этот момент: " + sources.map(name).join(", ")
      : undefined,
  );
  entry(
    "Первое особое умение",
    signature?.tick,
    signature
      ? (options.skillNames?.[signature.skill] ?? signature.skill) +
          " · " +
          name(signature.actor)
      : "Ни один боец не применил",
    signature
      ? "Цель: " +
          signature.targets.map(name).join(", ") +
          (effects.length
            ? " · " +
              effects
                .map((e) => (e === "shield" ? "щит" : "контроль"))
                .join(", ")
            : "")
      : undefined,
  );
  const actions = add(dialog, "footer");
  const close = () => {
    if (dialog.open) dialog.close();
    dialog.remove();
  };
  const choices: [string, () => void][] = [];
  if (options.backToMap) choices.push(["На карту похода", options.backToMap]);
  if (result.outcome === "attacker_win" && options.nextEncounter)
    choices.push(["Следующая вылазка", options.nextEncounter]);
  choices.push(
    ["Изменить строй", options.formation],
    ["Повтор", options.replay],
  );
  for (const [label, action] of choices) {
    const button = add(actions, "button", label);
    button.type = "button";
    button.onclick = () => {
      close();
      action();
    };
  }
  dialog.addEventListener("cancel", (e) => {
    e.preventDefault();
    close();
    options.formation();
  });
  host.append(dialog);
  dialog.showModal();
  return close;
}
