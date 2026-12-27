/** Pure rule: move the first scout to the rear without mutating the caller's line. */
export function rotateVanguard<T>(line: readonly T[]): T[] {
  return [...line.slice(1), ...line.slice(0, 1)];
}
