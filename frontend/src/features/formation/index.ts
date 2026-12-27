import type { Hero, Roster } from "../../entities/party/index.js";

/** Slot 0/1 is the vanguard, 2/3/4 the rear. The caller never sees mutable state. */
export function createFormation(catalog: Roster) {
  const byId = new Map(catalog.heroes.map((h) => [h.heroId, h]));
  const slots = [...(catalog.encounters[0]?.baseline ?? [])].sort(
    (a, b) => a.slot - b.slot,
  );
  if (
    slots.length !== 5 ||
    slots.some((p, i) => p.slot !== i + 1 || !byId.has(p.heroId)) ||
    new Set(slots.map((p) => p.heroId)).size !== 5
  )
    throw Error("Некорректный исходный строй");
  let members = slots.map((p) => p.heroId);
  return {
    members: (): readonly Hero[] => members.map((id) => byId.get(id)!),
    deploy: (id: string, target: number): boolean => {
      if (
        !byId.has(id) ||
        !Number.isInteger(target) ||
        target < 0 ||
        target >= members.length ||
        members[target] === id
      )
        return false;
      const next = [...members];
      const old = next.indexOf(id);
      if (old !== -1) next[old] = next[target]!;
      next[target] = id;
      members = next;
      return true;
    },
    payload: () => members.map((heroId, i) => ({ slot: i + 1, heroId })),
  };
}
export type Formation = ReturnType<typeof createFormation>;
