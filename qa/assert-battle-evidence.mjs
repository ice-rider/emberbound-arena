import { lstatSync, readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import assert from "node:assert/strict";

const dir = "out/battle-allure-results";
const rows = readdirSync(dir)
  .filter((p) => p.endsWith("-result.json"))
  .map((p) => JSON.parse(readFileSync(join(dir, p))));
const cases = [
  {
    suite: "phone-chromium",
    tag: "портретный Chromium",
    size: [360, 800],
    photos: [
      "formation",
      "baseline-field",
      "baseline-result",
      "counter-field",
      "counter-result",
    ],
    receipts: ["baseline-receipt", "counter-receipt"],
  },
  {
    suite: "desktop-chromium",
    tag: "Chromium ПК",
    size: [1366, 768],
    photos: ["desktop-field"],
    receipts: ["desktop-receipt"],
  },
  {
    suite: "phone-webkit",
    tag: "портретный WebKit",
    size: [360, 800],
    photos: ["webkit-field", "webkit-result"],
    receipts: ["webkit-receipt"],
  },
];
const bytes = (row, name) => {
  const all = (step) => [
    ...(step.attachments ?? []),
    ...(step.steps ?? []).flatMap(all),
  ];
  const selected = all(row).filter((a) => a.name === name);
  assert.equal(selected.length, 1, `${name}: expected one actual attachment`);
  const file = selected[0].source;
  assert.match(file, /^[A-Za-z0-9][A-Za-z0-9_.-]*$/);
  const path = join(dir, file);
  assert.ok(lstatSync(path).isFile());
  return readFileSync(path);
};
// Keep the original three journeys strict; the separate streaming scenarios
// carry actual network observations rather than the old scripted combat receipts.
const streaming = rows.filter((r) =>
  r.fullName?.startsWith("atlas-stream.spec.mjs"),
);
const played = rows.filter((r) => !streaming.includes(r));
assert.equal(streaming.length, 4, "Missing or repeated atlas checks");
for (const [width, height] of [
  [320, 568],
  [390, 844],
  [1440, 900],
]) {
  const found = streaming.filter((r) => r.name.endsWith("isolation " + width));
  assert.equal(found.length, 1);
  assert.equal(found[0].status, "passed");
  const rec = JSON.parse(bytes(found[0], "cold-boot-network"));
  assert.deepEqual(rec.viewport, [width, height]);
  assert.ok(rec.coldMs > 0 && rec.transfer.length && rec.serverCatalog);
  assert.deepEqual(
    rec.cold.sort(),
    [
      "index.v1.json",
      "v1/manifest.json",
      "v1/arena.webp",
      "v1/fx.webp",
      "v1/heroes.webp",
      "v1/portraits.webp",
    ]
      .map((p) => "/art/battle/" + p)
      .sort(),
  );
  assert.deepEqual(
    rec.requestsAfter.sort(),
    ["heroes.webp", "manifest.json", "portraits.webp"]
      .map((p) => "/art/battle/shoal-v1/" + p)
      .sort(),
  );
  const png = bytes(found[0], "actual-battle");
  assert.deepEqual(
    [png.readUInt32BE(16), png.readUInt32BE(20)],
    [width, height],
  );
}
const retry = streaming.find(
  (r) =>
    r.name ===
    "Asset failure then navigation cancellation preserves real retry",
);
assert.equal(retry?.status, "passed");
const failures = JSON.parse(bytes(retry, "failure-cancel-retry-network"));
assert.equal(
  failures.filter((p) => p === "/art/battle/index.v1.json").length,
  3,
);
assert.ok(
  failures.filter((p) => p === "/art/battle/shoal-v1/heroes.webp").length >= 2,
);
assert.equal(
  played.length,
  cases.length,
  "Each browser journey must run once; skip/retry evidence is invalid",
);
for (const c of cases) {
  const found = played.filter((r) =>
    r.labels?.some((l) => l.name === "parentSuite" && l.value === c.suite),
  );
  assert.equal(found.length, 1, c.tag);
  const row = found[0];
  assert.equal(row.status, "passed", c.tag);
  const trace = bytes(row, "trace");
  assert.ok(
    trace.length > 22 && trace.readUInt32LE(0) === 0x04034b50,
    "Invalid Playwright trace",
  );
  for (const name of c.photos) {
    const p = bytes(row, name);
    assert.ok(p.subarray(0, 8).equals(Buffer.from("89504e470d0a1a0a", "hex")));
    assert.equal(p.toString("ascii", 12, 16), "IHDR");
    assert.deepEqual([p.readUInt32BE(16), p.readUInt32BE(20)], c.size);
    assert.equal(p.toString("ascii", p.length - 8, p.length - 4), "IEND");
  }
  for (const name of c.receipts) {
    const v = JSON.parse(bytes(row, name));
    assert.ok(
      v.battleId &&
        v.events > 0 &&
        v.endTick > 0 &&
        v.formation.length === 5 &&
        v.draws.length === 10,
    );
    assert.ok(
      v.draws.every((d) => d.visible && d.width >= 20 && d.height >= 20),
    );
  }
  if (c.suite === "desktop-chromium") {
    const p = JSON.parse(bytes(row, "cloud-render-profile"));
    assert.ok(
      p.durationSeconds >= 1.9 &&
        p.frames > 1 &&
        p.frameP95Ms > 0 &&
        Number.isFinite(p.mainThreadCpuPercentOneCore),
    );
    assert.equal(
      p.hardwareGpuBusyPercent,
      null,
      "Do not misrepresent process CPU as GPU utilization",
    );
  }
}
assert.ok(
  lstatSync("out/battle-report/index.html").size > 1000,
  "Allure report missing",
);
console.log(
  "Verified 4 streaming scenarios, 3 played journeys, receipts, viewport PNGs, traces and measured frame profile.",
);
