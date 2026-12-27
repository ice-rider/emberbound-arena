import type { AtlasEntry } from "../../shared/page.js";
export const battle: AtlasEntry = {
  chapter: "Вылазка",
  title: "Пепельный брод",
  location: "Переход через Мелководье",
  description:
    "Мост смыло паводком. На том берегу видна тропа. Реши, кто поведёт отряд через брод.",
  action: "Выбрать авангард",
  scene: "battle",
};
export { launchBattle } from "./launch.js";
