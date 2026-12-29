import { publishWave2 } from "./wave2-release.mjs";
import { writeAtlasIndex } from "./atlas-index.mjs";
import { execFileSync } from "node:child_process";
import { cp, mkdir, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { createRequire } from "node:module";
import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";
import path from "node:path";

const root = fileURLToPath(new URL("../", import.meta.url));
const dist = path.join(root, "dist");
const tsc = createRequire(import.meta.url).resolve("typescript/bin/tsc");
// Base code/data and small UI art now reported separately from the explicit artwork packs below.
const coreLimit = 96 * 1024;

// Only remove generated files; stale JS must not survive when a module is renamed.
await rm(dist, { recursive: true, force: true });
await mkdir(dist, { recursive: true });
execFileSync(process.execPath, [tsc, "-p", "tsconfig.json"], {
  cwd: root,
  stdio: "inherit",
});
await cp(path.join(root, "public"), dist, { recursive: true });
const mode = process.env.EMBER_GAME_MODE ?? "campaign";
if (!["training", "campaign"].includes(mode))
  throw Error("Unknown EMBER_GAME_MODE");
if (mode === "training") {
  const index = path.join(dist, "index.html");
  await writeFile(
    index,
    (await readFile(index, "utf8")).replace(
      'data-game-mode="campaign"',
      'data-game-mode="training"',
    ),
  );
}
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

await cp(
  path.join(root, "../content/acquisition/v1/pool.json"),
  path.join(dist, "content/shoal.json"),
);
const shoalArt = path.join(root, "../art/battle/shoal-v1");
{
  const dest = path.join(dist, "art/battle/shoal-v1");
  await mkdir(dest, { recursive: true });
  for (const name of [
    "manifest.json",
    "heroes.webp",
    "portraits.webp",
    "avren.webp",
    "liora.webp",
    "veskar.webp",
  ])
    await cp(path.join(shoalArt, name), path.join(dest, name));
}
const wave2dirs = await publishWave2(root, dist);
await writeAtlasIndex(path.join(dist, "art/battle"), [
  "v1",
  "shoal-v1",
  ...wave2dirs,
]);
// Each full-body illustration is requested only when the corresponding hero detail opens.
const detailDir = path.join(dist, "art/hero-detail");
await mkdir(detailDir, { recursive: true });
const ids = [
  ...JSON.parse(await readFile(path.join(dist, "content/roster.json"), "utf8"))
    .heroes,
  ...JSON.parse(await readFile(path.join(dist, "content/shoal.json"), "utf8"))
    .weights,
].map((h) => h.heroId);
for (const id of ids)
  await cp(
    path.join(root, "../art/hero-detail", id + ".webp"),
    path.join(detailDir, id + ".webp"),
  );
// Derived read-only UI catalog; single authoritative content source as before.
const gear = JSON.parse(
  await readFile(
    path.join(root, "../content/equipment/v1/equipment.json"),
    "utf8",
  ),
);
const standard = JSON.parse(
  await readFile(path.join(root, "../content/catalog/v1/roster.json"), "utf8"),
);
const extra = JSON.parse(
  await readFile(
    path.join(root, "../content/acquisition/v1/pool.json"),
    "utf8",
  ),
);
await writeFile(
  path.join(dist, "content/equipment-view.json"),
  JSON.stringify({
    ...gear,
    heroes: [...standard.heroes, ...extra.recruits].map(
      ({ heroId, role, name }) => ({ heroId, role, name }),
    ),
  }),
);
let equipment = 0;
let details = 0,
  largestDetail = 0;
let wave2Images = 0,
  wave2Code = 0,
  wave2Details = 0;
const wave2Ids = wave2dirs.length
  ? new Set(
      JSON.parse(
        await readFile(path.join(dist, "content/wave2.json"), "utf8"),
      ).heroes.map((h) => h.heroId + ".webp"),
    )
  : new Set();
let collection = 0,
  shoalImages = 0,
  starterImages = 0,
  environmentImages = 0;
const entries = await readdir(dist, { recursive: true, withFileTypes: true });
let core = 0,
  campaign = 0,
  upgrade = 0;
for (const item of entries.filter((e) => e.isFile())) {
  const full = path.join(item.parentPath, item.name);
  const bytes = gzipSync(await readFile(full), { level: 9 }).byteLength;
  if (
    ["art/battle/v1/heroes.webp", "art/battle/v1/portraits.webp"].some(
      (p) => path.join(dist, p) === full,
    )
  )
    starterImages += bytes;
  else if (
    ["art/battle/v1/arena.webp", "art/classic-campaign.webp"].some(
      (p) => path.join(dist, p) === full,
    )
  )
    environmentImages += bytes;
  else if (full.startsWith(detailDir + path.sep)) {
    if (wave2Ids.has(item.name)) wave2Details += bytes;
    else details += bytes;
    largestDetail = Math.max(largestDetail, bytes);
  } else if (
    wave2dirs.some((d) =>
      full.startsWith(path.join(dist, "art/battle", d) + path.sep),
    )
  )
    wave2Images += bytes;
  else if (
    full.startsWith(path.join(dist, "pages/wave2") + path.sep) ||
    ["content/wave2.json", "wave2.css"].some((p) => path.join(dist, p) === full)
  )
    wave2Code += bytes;
  else if (full.startsWith(path.join(dist, "art/battle/shoal-v1") + path.sep))
    shoalImages += bytes;
  else if (
    full.startsWith(path.join(dist, "pages/equipment") + path.sep) ||
    full.startsWith(path.join(dist, "features/equipment") + path.sep) ||
    ["equipment.css", "content/equipment-view.json"].some(
      (f) => full === path.join(dist, f),
    )
  )
    equipment += bytes;
  else if (
    ["collection.css", "content/shoal.json"].some(
      (p) => path.join(dist, p) === full,
    ) ||
    ["features/recruitment", "pages/collection"].some((p) =>
      full.startsWith(path.join(dist, p) + path.sep),
    )
  )
    collection += bytes;
  else if (
    full === path.join(dist, "app/formation-native.js") ||
    full.startsWith(path.join(dist, "features/hero-upgrade") + path.sep) ||
    full === path.join(dist, "hero-upgrade.css")
  )
    upgrade += bytes;
  else if (
    full === path.join(dist, "app/campaign.js") ||
    full.startsWith(path.join(dist, "features/campaign") + path.sep) ||
    full.startsWith(path.join(dist, "pages/campaign") + path.sep) ||
    full === path.join(dist, "campaign.css")
  )
    campaign += bytes;
  else core += bytes;
}
console.log(
  `Deployable frontend: ${core + campaign + upgrade + collection + shoalImages + starterImages + environmentImages + details + equipment + wave2Images + wave2Code + wave2Details} B gzip per-file sum; shared core (including native-party and recruit lookup) ${core}/${coreLimit}, campaign modules (hub imports a subset) ${campaign}/16384, shoal & collection modules ${collection}/12288 + art ${shoalImages}/196608, native formation + on-demand upgrade ${upgrade}/6144; starter art (cold campaign) ${starterImages}/393216, original scenery ${environmentImages}/614400, on-demand selected hero details ${details}/786432 (single largest ${largestDetail}/65536), equipment modules + rules ${equipment}/12288.`,
);
console.log(
  `Wave2 optional art ${wave2Images}/491520, HQ ${wave2Details}/458752, code ${wave2Code}/12288.`,
);
if (
  wave2Images > 491520 ||
  wave2Details > 458752 ||
  wave2Code > 12288 ||
  !equipment ||
  equipment > 12288 ||
  starterImages > 393216 ||
  !starterImages ||
  environmentImages > 614400 ||
  !environmentImages ||
  collection > 12288 ||
  !details ||
  details > 786432 ||
  largestDetail > 65536 ||
  !shoalImages ||
  shoalImages > 196608 ||
  core > coreLimit ||
  campaign > 16384 ||
  upgrade > 6144 ||
  !upgrade
)
  throw Error("Frontend transfer budget exceeded");
