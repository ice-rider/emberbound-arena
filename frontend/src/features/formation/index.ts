import { rotateVanguard } from "../../engine/squad.js";
import { startingParty, type Scout } from "../../entities/party/index.js";

export function createFormation() {
  let line: Scout[] = [...startingParty];
  return {
    members: (): readonly Scout[] => [...line],
    advance: () => {
      line = rotateVanguard(line);
    },
  };
}
