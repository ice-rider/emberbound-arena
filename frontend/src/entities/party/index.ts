export {
  fetchRoster,
  schools,
  roles,
  groups,
  type Hero,
  type Roster,
} from "./catalog.js";
export async function shoalHeroes() {
  const mod = await import("./shoal.js");
  return mod.shoalHeroes();
}
