import type { Hero } from "./catalog.js";
let pool: Promise<Hero[]> | undefined;
export function shoalHeroes() {
  return (pool ??= fetch("./content/shoal.json")
    .then(async (r) => {
      if (!r.ok) throw Error("Каталог отмели недоступен");
      const v = (await r.json()) as { recruits: Hero[] };
      if (v.recruits.length !== 3) throw Error("Неверный каталог отмели");
      return v.recruits;
    })
    .catch((e) => {
      pool = undefined;
      throw e;
    }));
}
