import { deployHero } from "../../engine/squad.js";
import {
  fetchRoster,
  type Hero,
  type Roster,
} from "../../entities/party/index.js";

/** Slot 0/1 is the vanguard, 2/3/4 the rear. The caller never sees mutable state. */
export function createFormation(catalog: Roster) {
  const byId = new Map(catalog.heroes.map((h) => [h.heroId, h]));
  const encounters = new Map(catalog.encounters.map((e) => [e.encounterId, e]));
  function baseline(id: string) {
    const slots = [...(encounters.get(id)?.baseline ?? [])].sort(
      (a, b) => a.slot - b.slot,
    );
    if (
      slots.length !== 5 ||
      slots.some((p, i) => p.slot !== i + 1 || !byId.has(p.heroId)) ||
      new Set(slots.map((p) => p.heroId)).size !== 5
    )
      throw Error("Некорректный исходный строй");
    return slots.map((p) => p.heroId);
  }
  let encounterId = catalog.encounters[0]?.encounterId ?? "";
  const owned = new Set(byId.keys());
  let members: readonly string[] = baseline(encounterId);
  return {
    encounter: () => encounters.get(encounterId)!,
    reset: (id = encounterId) => {
      const next = baseline(id);
      encounterId = id;
      members = next;
    },
    selectEncounter(id: string) {
      if (!encounters.has(id)) throw Error("Неизвестное столкновение");
      encounterId = id;
    },
    members: (): readonly Hero[] => members.map((id) => byId.get(id)!),
    deploy: (id: string, target: number): boolean => {
      const next = deployHero(members, owned, id, target);
      if (next === members) return false;
      members = next;
      return true;
    },
    payload: () => members.map((heroId, i) => ({ slot: i + 1, heroId })),
  };
}
export type Formation = ReturnType<typeof createFormation>;

function startSession() {
  return fetchRoster().then((catalog) => ({
    catalog,
    squad: createFormation(catalog),
  }));
}
let session: ReturnType<typeof startSession> | undefined;
/** Shared also by battle submission: (await getPartySession()).squad.payload(). */
export function getPartySession() {
  return (session ??= startSession().catch((error) => {
    session = undefined;
    throw error;
  }));
}
