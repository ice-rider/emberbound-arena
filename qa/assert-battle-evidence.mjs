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
assert.equal(
  rows.length,
  cases.length,
  "Each browser journey must run once; skip/retry evidence is invalid",
);
for (const c of cases) {
  const found = rows.filter((r) =>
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
  "Verified 3 played journeys, receipts, viewport PNGs, traces and measured frame profile.",
);
