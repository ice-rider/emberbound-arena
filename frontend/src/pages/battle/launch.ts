import {
  simulateBattle,
  type EncounterRequest,
} from "../../shared/api/battle.js";
import {
  mountBattlefield,
  type StageOptions,
  type Battlefield,
} from "../../widgets/battlefield/index.js";
/** Returns only a server-backed battle. A network error is never replaced with a sample replay. */
export async function launchBattle(
  host: HTMLElement,
  request: EncounterRequest,
  options: Omit<StageOptions, "fixture"> = {},
): Promise<Battlefield> {
  const pending = document.createElement("p");
  pending.setAttribute("role", "status");
  pending.textContent = "Отряд выходит на поле…";
  host.replaceChildren(pending);
  try {
    const result = await simulateBattle(request, options.signal);
    options.signal?.throwIfAborted();
    return await mountBattlefield(
      host,
      result,
      new URL("../../art/battle/v1/", import.meta.url),
      options,
    );
  } catch (error) {
    if (!options.signal?.aborted && host.contains(pending)) {
      pending.setAttribute("role", "alert");
      pending.textContent =
        error instanceof Error ? error.message : "Бой недоступен.";
    }
    throw error;
  }
}
