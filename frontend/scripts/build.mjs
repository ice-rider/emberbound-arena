import { execFileSync } from "node:child_process";
import { cp, mkdir, readFile, readdir, rm } from "node:fs/promises";
import { createRequire } from "node:module";
import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";
import path from "node:path";

const root = fileURLToPath(new URL("../", import.meta.url));
const dist = path.join(root, "dist");
const tsc = createRequire(import.meta.url).resolve("typescript/bin/tsc");
const coreLimit = 200 * 1024;
// An optional illustrated location used exclusively on the camp route. Do not mask core growth.
const campLimit = 52 * 1024;

// Only remove generated files; stale JS must not survive when a module is renamed.
await rm(dist, { recursive: true, force: true });
await mkdir(dist, { recursive: true });
execFileSync(process.execPath, [tsc, "-p", "tsconfig.json"], {
  cwd: root,
  stdio: "inherit",
});
await cp(path.join(root, "public"), dist, { recursive: true });
// The battle screen shares one versioned atlas with the formation editor. Only runtime files ship.
const battleArt = path.join(root, "../art/battle/v1");
await mkdir(path.join(dist, "art/battle/v1"), { recursive: true });
for (const filename of [
  "manifest.json",
  "heroes.webp",
  "portraits.webp",
  "fx.webp",
  "arena.webp",
])
  await cp(
    path.join(battleArt, filename),
    path.join(dist, "art/battle/v1", filename),
  );

// Read the accepted content catalog; do not maintain a second frontend stat table.
await mkdir(path.join(dist, "content"), { recursive: true });
await cp(
  path.join(root, "../content/catalog/v1/roster.json"),
  path.join(dist, "content/roster.json"),
);

const entries = await readdir(dist, { recursive: true, withFileTypes: true });
let core = 0,
  camp = 0;
for (const item of entries.filter((e) => e.isFile())) {
  const full = path.join(item.parentPath, item.name);
  const bytes = gzipSync(await readFile(full), { level: 9 }).byteLength;
  if (full === path.join(dist, "art/ash-weir.webp")) camp += bytes;
  else core += bytes;
}
console.log(
  `Deployable frontend: ${core + camp} B gzip per-file sum; core ${core}/${coreLimit}, camp-only illustration ${camp}/${campLimit}.`,
);
if (!camp || camp > campLimit || core > coreLimit)
  throw Error("Frontend transfer budget exceeded");
