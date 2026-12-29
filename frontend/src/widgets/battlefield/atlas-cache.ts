// Cache only successful, decoded values. Separate requests never inherit a cancelled
// route's signal. Failed or aborted keys remain retryable without clearing other packs.
export class CompletedCache<T> {
  private readonly ready = new Map<string, T>();
  async get(
    url: URL,
    signal: AbortSignal | undefined,
    read: () => Promise<T>,
  ): Promise<T> {
    signal?.throwIfAborted();
    const key = url.href;
    if (this.ready.has(key)) return this.ready.get(key)!;
    const value = await read();
    signal?.throwIfAborted();
    this.ready.set(key, value);
    return value;
  }
}

export function readPackIndex(data: unknown): ReadonlyMap<string, string> {
  if (
    !data ||
    typeof data !== "object" ||
    !("version" in data) ||
    data.version !== 1 ||
    !("packs" in data) ||
    !data.packs ||
    typeof data.packs !== "object" ||
    Array.isArray(data.packs)
  )
    throw Error("Неизвестный индекс атласов");
  const byHero = new Map<string, string>();
  for (const [dir, ids] of Object.entries(data.packs)) {
    if (!/^[a-z][a-z0-9-]*$/.test(dir) || !Array.isArray(ids) || !ids.length)
      throw Error("Некорректный набор графики");
    for (const id of ids) {
      if (
        typeof id !== "string" ||
        !/^[a-z][a-z0-9_-]*$/.test(id) ||
        byHero.has(id)
      )
        throw Error("Неоднозначный ID героя в атласах");
      byHero.set(id, dir);
    }
  }
  return byHero;
}

export function selectedPacks(
  index: ReadonlyMap<string, string>,
  ids: readonly string[],
): string[] {
  return [
    ...new Set(
      ids.map((id) => {
        const dir = index.get(id);
        if (!dir) throw Error("Нет графики героя: " + id);
        return dir;
      }),
    ),
  ];
}
