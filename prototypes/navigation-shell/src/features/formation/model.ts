import { rotateVanguard } from "../../engine/squad.js";
import { startingParty } from "../../entities/party/model.js";
export function createFormation() {
  let line = [...startingParty];
  return { members: () => [...line], advance: () => { line = rotateVanguard(line); } };
}
