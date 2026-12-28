type Pixel = [number, number];
export interface Sprite {
  row: number;
  pivot: Pixel;
  cast: Pixel;
}
interface Manifest {
  heroes: Record<string, Sprite>;
  poses: Record<
    "idle" | "breathe" | "windup" | "attack" | "recover" | "hit" | "ko",
    number
  >;
  effects: Record<string, { row: number; frames: number }>;
  assets: Record<"heroes" | "portraits" | "fx" | "arena", string>;
}
export interface Art {
  manifest: Manifest;
  heroes: HTMLImageElement;
  extra?: { heroes: HTMLImageElement; ids: Set<string> };
  arena: HTMLImageElement;
  fx: HTMLImageElement;
}
export async function loadArt(
  folder: URL,
  ids: readonly string[] = [],
): Promise<Art> {
  const response = await fetch(new URL("manifest.json", folder));
  if (!response.ok) throw Error("Не удалось загрузить атлас арены");
  const manifest: Manifest = await response.json();
  async function image(key: keyof Manifest["assets"]) {
    const src = manifest.assets[key];
    if (!src) throw Error("Неполный атлас арены: " + key);
    const img = new Image();
    img.src = new URL(src, folder).href;
    await img.decode();
    return img;
  }
  const [heroes, arena, fx] = await Promise.all([
    image("heroes"),
    image("arena"),
    image("fx"),
  ]);
  if (ids.some((id) => !Object.hasOwn(manifest.heroes, id))) {
    const dir = new URL("../shoal-v1/", folder);
    const res = await fetch(new URL("manifest.json", dir));
    if (!res.ok) throw Error("Атлас отмели недоступен");
    const extension = (await res.json()) as { heroes: Record<string, Sprite> };
    const sheet = new Image();
    sheet.src = new URL("heroes.webp", dir).href;
    await sheet.decode();
    return {
      manifest: {
        ...manifest,
        heroes: { ...manifest.heroes, ...extension.heroes },
      },
      heroes,
      arena,
      fx,
      extra: { heroes: sheet, ids: new Set(Object.keys(extension.heroes)) },
    };
  }
  return { manifest, heroes, arena, fx };
}
