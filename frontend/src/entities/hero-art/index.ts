/** ART-07's atlas order is independent of sorting, role filters and squad slots. */
const rows = [
  "orra",
  "iven",
  "vey",
  "tovrin",
  "saeli",
  "brannoc",
  "neme",
  "kirsa",
  "elun",
  "drost",
];
async function sheet(
  file: string,
  cell: number,
  orientation: "across" | "down",
) {
  const url = "./art/battle/v1/" + file,
    image = new Image();
  image.src = url;
  await image.decode();
  const cols = image.naturalWidth / cell,
    height = image.naturalHeight / cell;
  if (
    !Number.isInteger(cols) ||
    !Number.isInteger(height) ||
    (orientation === "across" ? cols : height) < rows.length
  )
    throw Error("Слишком маленький атлас: " + file);
  return (id: string) => {
    const index = rows.indexOf(id);
    if (index < 0) throw Error("Нет изображения для " + id);
    const x = orientation === "across" ? index : 0,
      y = orientation === "down" ? index : 0;
    return (
      "background-image:url(" +
      url +
      ");background-size:" +
      cols * 100 +
      "% " +
      height * 100 +
      "%;background-position:" +
      (cols > 1 ? (x / (cols - 1)) * 100 : 0) +
      "% " +
      (height > 1 ? (y / (height - 1)) * 100 : 0) +
      "%;"
    );
  };
}
export async function loadFrames() {
  const [sprite, portrait] = await Promise.all([
    sheet("heroes.webp", 96, "down"),
    sheet("portraits.webp", 64, "across"),
  ]);
  return { sprite, portrait };
}
