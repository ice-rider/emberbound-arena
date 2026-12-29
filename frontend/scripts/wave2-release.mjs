import { readFile, writeFile, mkdir, cp } from "node:fs/promises";
import path from "node:path";
const DIRS = ["vault-v1", "frontier-v1"];
export async function publishWave2(root, dist) {
  const source = path.join(root, "../art/battle");
  const manifests = await Promise.all(
    DIRS.map(async (d) => {
      try {
        return JSON.parse(
          await readFile(path.join(source, d, "manifest.json"), "utf8"),
        );
      } catch (e) {
        if (e.code === "ENOENT") return null;
        throw e;
      }
    }),
  );
  if (manifests.every((m) => !m)) return [];
  if (manifests.some((m) => !m)) throw Error("Partial Wave2 art release");
  const catalog = JSON.parse(
    await readFile(
      path.join(root, "../content/catalog/wave2/v1/extension.json"),
      "utf8",
    ),
  );
  const expected = catalog.heroes.map((h) => h.heroId).sort();
  const actual = manifests.flatMap((m) => Object.keys(m.heroes)).sort();
  if (
    expected.length !== 7 ||
    JSON.stringify(actual) !== JSON.stringify(expected) ||
    new Set(actual).size !== 7
  )
    throw Error("Wave2: art and catalog do not match");
  const packages = {};
  for (const [i, d] of DIRS.entries()) {
    const m = manifests[i],
      dest = path.join(dist, "art/battle", d);
    if (
      m.version !== 1 ||
      m.heroCell !== 96 ||
      m.portraitCell !== 64 ||
      m.facing !== "right"
    )
      throw Error("Incompatible atlas " + d);
    await mkdir(dest, { recursive: true });
    for (const name of ["manifest.json", "heroes.webp", "portraits.webp"])
      await cp(path.join(source, d, name), path.join(dest, name));
    packages[d] = Object.keys(m.heroes);
  }
  await mkdir(path.join(dist, "art/hero-detail"), { recursive: true });
  for (const id of expected)
    await cp(
      path.join(root, "../art/hero-detail", id + ".webp"),
      path.join(dist, "art/hero-detail", id + ".webp"),
    );
  await writeFile(
    path.join(dist, "content/wave2.json"),
    JSON.stringify({
      catalogVersion: catalog.catalogVersion,
      packages,
      heroes: catalog.heroes.map(
        ({ heroId, name, title, school, role, baseStats, signature }) => ({
          heroId,
          name,
          title,
          school,
          role,
          baseStats: {
            hp: baseStats.hp,
            attack: baseStats.attack,
            defense: baseStats.defense,
          },
          signature: { id: signature.id, display: signature.display },
        }),
      ),
    }),
  );
  const index = path.join(dist, "index.html");
  await writeFile(
    index,
    (await readFile(index, "utf8")).replace(
      "<html ",
      '<html data-wave2="ready" ',
    ),
  );
  return DIRS;
}
