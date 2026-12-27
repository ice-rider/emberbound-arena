// Dev/QA-only entry point: never used as a fallback for a failed live battle.
import { mountBattlefield } from "../widgets/battlefield/index.js";
import type { BattleResult } from "../engine/battle/replay.js";
const host = document.querySelector<HTMLElement>("#field")!;
try {
  const response = await fetch("./fixtures/battle-art-direction.json");
  if (!response.ok) throw Error("Тестовая запись недоступна");
  const result: BattleResult = await response.json();
  const view = await mountBattlefield(
    host,
    result,
    new URL("./art/battle/v1/", location.href),
    { fixture: true },
  );
  window.addEventListener("pagehide", () => view.dispose(), { once: true });
} catch (error) {
  host.textContent =
    error instanceof Error ? error.message : "Не удалось открыть поле";
}
