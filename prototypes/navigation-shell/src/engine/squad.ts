/** Pure gameplay rule. Neither browser APIs nor HTTP contracts belong here. */
export function rotateVanguard<T>(line: readonly T[]): T[] {
  return line.length > 1 ? [...line.slice(1), line[0]] : [...line];
}
