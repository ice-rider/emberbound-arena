import type { AtlasEntry } from "../../shared/page.js";
export const battle: AtlasEntry = {
  chapter: "Вылазка",
  title: "Поле боя",
  location: "Вылазка",
  description: "Автоматический бой пяти героев против пяти противников.",
  action: "Вернуться к составу",
  scene: "battle",
};
export { launchBattle } from "./launch.js";
export { launchBattleWithResult } from "./with-result.js";
