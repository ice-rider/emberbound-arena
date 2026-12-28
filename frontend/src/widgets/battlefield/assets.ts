type Pixel = [number, number];
export interface Sprite {
  row: number;
  pivot: Pixel;
  cast: Pixel;
}
interface Manifest {
  heroes: Record<string, Sprite>;
  heroCell: number;
  portraitCell: number;
  fxCell: number;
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
  extra?: {
    heroes: HTMLImageElement;
    portraits: HTMLImageElement;
    ids: Set<string>;
  };
  arena: HTMLImageElement;
  portraits: HTMLImageElement;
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
  const [heroes, arena, fx, portraits] = await Promise.all([
    image("heroes"),
    image("arena"),
    image("fx"),
    image("portraits"),
  ]);
  if (ids.some((id) => !Object.hasOwn(manifest.heroes, id))) {
    const dir = new URL("../shoal-v1/", folder);
    const res = await fetch(new URL("manifest.json", dir));
    if (!res.ok) throw Error("Атлас отмели недоступен");
    const extension = (await res.json()) as Pick<
      Manifest,
      "heroes" | "heroCell" | "portraitCell"
    >;
    if (
      extension.heroCell !== manifest.heroCell ||
      extension.portraitCell !== manifest.portraitCell
    )
      throw Error("Атласы героев имеют несовместимые размеры");
    const sheet = new Image(),
      faces = new Image();
    sheet.src = new URL("heroes.webp", dir).href;
    faces.src = new URL("portraits.webp", dir).href;
    await Promise.all([sheet.decode(), faces.decode()]);
    return {
      manifest: {
        ...manifest,
        heroes: { ...manifest.heroes, ...extension.heroes },
      },
      heroes,
      arena,
      fx,
      portraits,
      extra: {
        heroes: sheet,
        portraits: faces,
        ids: new Set(Object.keys(extension.heroes)),
      },
    };
  }
  return { manifest, heroes, arena, fx, portraits };
}
