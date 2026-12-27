/** Place an owned hero into a slot; swap if already deployed. Never mutate the input array. */
export function deployHero<T>(
  members: readonly T[],
  available: ReadonlySet<T>,
  hero: T,
  target: number,
): readonly T[] {
  if (
    !available.has(hero) ||
    !Number.isInteger(target) ||
    target < 0 ||
    target >= members.length ||
    members[target] === hero
  )
    return members;
  const next = [...members],
    old = next.indexOf(hero);
  if (old !== -1) next[old] = next[target]!;
  next[target] = hero;
  return next;
}
