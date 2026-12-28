import type { EncounterRequest } from "../../shared/api/battle.js";
import type {
  Battlefield,
  StageOptions,
} from "../../widgets/battlefield/index.js";
import { showDebrief } from "../../widgets/battle-result/index.js";
import { launchBattle } from "./launch.js";

/** Only launch makes a network request. Retrying an encounter requires a new formation submission. */
export async function launchBattleWithResult(
  host: HTMLElement,
  request: EncounterRequest,
  options: Omit<StageOptions, "onFinish" | "fixture"> & {
    skillNames?: Readonly<Record<string, string>>;
    nextEncounter?(): void;
    formation(): void;
  },
): Promise<Battlefield> {
  let close: (() => void) | undefined;
  const field = await launchBattle(host, request, {
    ...options,
    onFinish(result) {
      close?.();
      close = showDebrief(host, result, {
        ...options,
        replay() {
          field.restart();
          host
            .querySelector<HTMLElement>("canvas")
            ?.focus({ preventScroll: true });
        },
      });
    },
  });
  return {
    replay: field.replay,
    restart() {
      close?.();
      field.restart();
    },
    dispose() {
      close?.();
      field.dispose();
    },
  };
}
