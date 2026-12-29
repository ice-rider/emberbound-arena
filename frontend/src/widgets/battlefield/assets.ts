import { CompletedCache, readPackIndex, selectedPacks } from "./atlas-cache.js";

type Pixel = [number, number];
export interface Sprite {
  row: number;
  pivot: Pixel;
  cast: Pixel;
}
interface PackManifest {
  version: number;
  heroes: Record<string, Sprite>;
  heroCell: number;
  portraitCell: number;
  poses: Record<
    "idle" | "breathe" | "windup" | "attack" | "recover" | "hit" | "ko",
    number
  >;
  assets: Record<"heroes" | "portraits", string>;
}
interface SceneManifest extends PackManifest {
  fxCell: number;
  effects: Record<string, { row: number; frames: number }>;
  assets: PackManifest["assets"] & Record<"fx" | "arena", string>;
}
interface Pack {
  manifest: PackManifest;
  heroes: HTMLImageElement;
  portraits: HTMLImageElement;
}
export interface Art {
  manifest: SceneManifest;
  arena: HTMLImageElement;
  fx: HTMLImageElement;
  sheetFor(id: string): Pack;
}
const indexes = new CompletedCache<ReadonlyMap<string, string>>();
const scenes = new CompletedCache<SceneManifest>();
const packs = new CompletedCache<Pack>();
const scenery = new CompletedCache<{
  arena: HTMLImageElement;
  fx: HTMLImageElement;
}>();

async function json(url: URL, signal?: AbortSignal): Promise<unknown> {
  const res = await fetch(url, signal ? { signal } : {});
  if (!res.ok) throw Error("Атлас не загрузился (HTTP " + res.status + ").");
  return res.json();
}
async function image(dir: URL, file: string, signal?: AbortSignal) {
  if (!/^[a-z0-9-]+\.webp$/.test(file)) throw Error("Некорректное имя атласа");
  signal?.throwIfAborted();
  const img = new Image();
  // Chromium can leave decode() pending when an in-flight src is removed.
  // Reject the route promise immediately as well as cancelling the request.
  let cancel: (() => void) | undefined;
  try {
    img.src = new URL(file, dir).href;
    if (signal) {
      await new Promise<void>((resolve, reject) => {
        cancel = () => {
          reject(signal.reason);
          img.removeAttribute("src");
        };
        signal.addEventListener("abort", cancel, { once: true });
        img.decode().then(resolve, reject);
      });
    } else await img.decode();
    signal?.throwIfAborted();
    return img;
  } finally {
    if (cancel) signal?.removeEventListener("abort", cancel);
  }
}

export async function loadArt(
  folder: URL,
  ids: readonly string[],
  signal?: AbortSignal,
): Promise<Art> {
  const indexURL = new URL("../index.v1.json", folder),
    baseURL = new URL("manifest.json", folder);
  const index = await indexes.get(indexURL, signal, async () =>
    readPackIndex(await json(indexURL, signal)),
  );
  const selected = selectedPacks(index, ids);
  const base = await scenes.get(baseURL, signal, async () => {
    const m = (await json(baseURL, signal)) as SceneManifest;
    if (
      m.version !== 1 ||
      !m.assets?.arena ||
      !m.assets?.fx ||
      !m.effects ||
      !m.poses
    )
      throw Error("Неполный атлас арены");
    return m;
  });
  const scene = scenery.get(folder, signal, async () => {
    const [arena, fx] = await Promise.all([
      image(folder, base.assets.arena, signal),
      image(folder, base.assets.fx, signal),
    ]);
    return { arena, fx };
  });
  const load = (dir: string) => {
    const url = new URL("../" + dir + "/", folder);
    return packs.get(url, signal, async () => {
      const m =
        dir === "v1"
          ? base
          : ((await json(
              new URL("manifest.json", url),
              signal,
            )) as PackManifest);
      if (
        m.version !== 1 ||
        m.heroCell !== base.heroCell ||
        m.portraitCell !== base.portraitCell ||
        Object.entries(base.poses).some(
          ([p, v]) => m.poses?.[p as keyof PackManifest["poses"]] !== v,
        )
      )
        throw Error("Несовместимый атлас: " + dir);
      const expected = [...index]
        .filter(([, pack]) => pack === dir)
        .map(([id]) => id);
      if (
        !m.heroes ||
        Object.keys(m.heroes).length !== expected.length ||
        expected.some((id) => !Object.hasOwn(m.heroes, id))
      )
        throw Error("Состав атласа не совпадает с индексом: " + dir);
      const rows = new Set<number>();
      for (const id of expected) {
        const { row, pivot, cast } = m.heroes[id]!;
        if (
          !Number.isInteger(row) ||
          row < 0 ||
          row >= expected.length ||
          rows.has(row) ||
          ![pivot, cast].every(
            (x) =>
              Array.isArray(x) && x.length === 2 && x.every(Number.isFinite),
          )
        )
          throw Error("Повреждён атлас героя: " + id);
        rows.add(row);
      }
      const [heroes, portraits] = await Promise.all([
        image(url, m.assets.heroes, signal),
        image(url, m.assets.portraits, signal),
      ]);
      if (
        heroes.naturalWidth !== 7 * m.heroCell ||
        heroes.naturalHeight !== expected.length * m.heroCell ||
        portraits.naturalWidth !== expected.length * m.portraitCell ||
        portraits.naturalHeight !== m.portraitCell
      )
        throw Error("Неверные размеры атласа: " + dir);
      return { manifest: m, heroes, portraits };
    });
  };
  const [environment, loaded] = await Promise.all([
    scene,
    Promise.all(selected.map(load)),
  ]);
  const byHero = new Map<string, Pack>();
  const heroes: Record<string, Sprite> = {};
  for (const pack of loaded) {
    Object.assign(heroes, pack.manifest.heroes);
    for (const id of Object.keys(pack.manifest.heroes)) byHero.set(id, pack);
  }
  return {
    ...environment,
    manifest: { ...base, heroes },
    sheetFor(id) {
      const sheet = byHero.get(id);
      if (!sheet) throw Error("Нет графики героя: " + id);
      return sheet;
    },
  };
}
