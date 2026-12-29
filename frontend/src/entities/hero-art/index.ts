interface Manifest {
  version: number;
  heroCell: number;
  portraitCell: number;
  poses: { idle: number; breathe: number };
  heroes: Record<string, { row: number }>;
}

async function sheet(
  dir: string,
  file: string,
  cell: number,
  m: Manifest,
  isHero: boolean,
) {
  const url = dir + file,
    image = new Image();
  image.src = url;
  await image.decode();
  const cols = image.naturalWidth / cell,
    rows = image.naturalHeight / cell;
  if (
    !Number.isInteger(cols) ||
    !Number.isInteger(rows) ||
    cols < 1 ||
    rows < 1
  )
    throw Error("Неверные размеры атласа");
  const pct = (index: number, total: number) =>
    total > 1 ? (index / (total - 1)) * 100 : 0;
  return (hero: string) => {
    const pos = m.heroes[hero]?.row,
      x = isHero ? m.poses.idle : pos,
      y = isHero ? pos : 0;
    if (
      x === undefined ||
      y === undefined ||
      !Number.isInteger(x) ||
      !Number.isInteger(y) ||
      x < 0 ||
      y < 0 ||
      x >= cols ||
      y >= rows
    )
      throw Error("Нет изображения для " + hero);
    return `background-image:url(${url});background-size:${cols * 100}% ${rows * 100}%;background-position:${pct(x, cols)}% ${pct(y, rows)}%;--breath:${pct(m.poses.breathe, cols)}%;`;
  };
}
export async function loadFrames(
  version: "v1" | "shoal-v1" | "vault-v1" | "frontier-v1" = "v1",
) {
  const dir = "./art/battle/" + version + "/";
  const response = await fetch(dir + "manifest.json");
  if (!response.ok) throw Error("Атлас героев недоступен");
  const m: Manifest = await response.json();
  if (m.version !== 1) throw Error("Неизвестная версия атласа");
  const [sprite, portrait] = await Promise.all([
    sheet(dir, "heroes.webp", m.heroCell, m, true),
    sheet(dir, "portraits.webp", m.portraitCell, m, false),
  ]);
  return { sprite, portrait };
}
