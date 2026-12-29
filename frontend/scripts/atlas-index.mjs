import { readFile, writeFile } from "node:fs/promises";
import path from "node:path";

// Register only released and copied packs. A draft content ID must never become selectable.
export async function writeAtlasIndex(root, directories) {
  const packs = {};
  const seen = new Set();
  for (const dir of directories) {
    if (!/^[a-z][a-z0-9-]*$/.test(dir) || Object.hasOwn(packs, dir))
      throw Error("Invalid atlas directory: " + dir);
    const m = JSON.parse(
      await readFile(path.join(root, dir, "manifest.json"), "utf8"),
    );
    const ids = Object.keys(m.heroes);
    if (!ids.length || m.version !== 1) throw Error("Invalid atlas: " + dir);
    for (const id of ids) {
      if (!/^[a-z][a-z0-9_-]*$/.test(id) || seen.has(id))
        throw Error("Ambiguous atlas ID: " + id);
      seen.add(id);
    }
    packs[dir] = ids;
  }
  await writeFile(
    path.join(root, "index.v1.json"),
    JSON.stringify({ version: 1, packs }),
  );
}
