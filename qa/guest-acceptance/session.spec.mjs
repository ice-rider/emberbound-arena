import { test, expect } from "@playwright/test";
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { resolve } from "node:path";
import { setTimeout as sleep } from "node:timers/promises";

const base = "http://127.0.0.1:4197";
const route = "/api/v1/";
const uuid = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/;
const root = resolve(import.meta.dirname, "../..");
function sql(query) {
  return execFileSync(
    "psql",
    [
      "-X",
      "-qAt",
      "-v",
      "ON_ERROR_STOP=1",
      "-d",
      process.env.GUEST_TEST_DSN,
      "-c",
      query,
    ],
    { encoding: "utf8" },
  ).trim();
}
async function start() {
  const proc = spawn(
    process.env.GUEST_TEST_API || resolve(root, "qa/out/bin/guest-api"),
    [],
    {
      env: {
        ...process.env,
        DATABASE_URL: process.env.GUEST_TEST_DSN,
        HTTP_ADDR: new URL(base).host,
        BATTLE_CATALOG_PATH: resolve(root, "content/catalog/v1/roster.json"),
      },
      stdio: "inherit",
    },
  );
  const exited = once(proc, "exit");
  const stop = async () => {
    if (proc.exitCode === null && proc.signalCode === null)
      proc.kill("SIGTERM");
    await exited;
  };
  try {
    for (let i = 0; i < 100; i++) {
      if (proc.exitCode !== null) throw Error("API exited before readiness");
      if (
        await fetch(base + "/readyz").then(
          (r) => r.ok,
          () => false,
        )
      )
        return stop;
      await sleep(50);
    }
    throw Error("API readiness timed out");
  } catch (e) {
    await stop();
    throw e;
  }
}
async function read(page, path, method = "GET") {
  return page.evaluate(
    async ({ path, method }) => {
      const response = await fetch(path, {
        method,
        credentials: "same-origin",
      });
      return {
        status: response.status,
        cache: response.headers.get("cache-control"),
        data: await response.json(),
      };
    },
    { path: route + path, method },
  );
}
test("two isolated guest browsers keep their own profiles and inventory across a real API restart", async ({
  browser,
}, info) => {
  expect(sql("SELECT current_database()")).toBe("guest_test");
  expect(sql("SELECT count(*) FROM guest_profiles")).toBe("0");
  let stop = await start();
  try {
    const alice = await browser.newContext(),
      bob = await browser.newContext();
    const a = await alice.newPage(),
      b = await bob.newPage();
    await Promise.all([a.goto(base + "/healthz"), b.goto(base + "/healthz")]);
    expect((await read(a, "profile")).status).toBe(401);
    expect((await read(a, "profile/wallet")).status).toBe(401);
    async function enter(page) {
      const result = await read(page, "session/guest", "POST");
      expect(result.status).toBe(201);
      expect(result.cache).toContain("no-store");
      expect(result.data.id).toMatch(uuid);
      return result.data;
    }
    const [pa, pb] = await Promise.all([enter(a), enter(b)]);
    expect(pa.id).not.toBe(pb.id);
    for (const page of [a, b]) {
      const wallet = await read(page, "profile/wallet");
      expect(wallet.status).toBe(200);
      expect(wallet.data).toEqual({ coins: "0" });
      expect(wallet.cache).toContain("no-store");
    }
    expect((await read(a, `profile/wallet?profileId=${pb.id}`)).status).toBe(400);
    for (const context of [alice, bob]) {
      const cookies = await context.cookies();
      const session = cookies.find((c) => c.name === "__Host-ember_guest");
      // Do not leak bearer values into Allure, even on assertion failure.
      expect(
        Boolean(
          session &&
          session.secure &&
          session.httpOnly &&
          session.path === "/" &&
          session.sameSite === "Lax",
        ),
      ).toBe(true);
    }
    expect(await a.evaluate(() => document.cookie)).not.toContain(
      "__Host-ember_guest",
    );
    expect((await read(a, "profile/inventory")).data).toEqual({ items: [] });
    sql(
      `INSERT INTO guest_inventory(profile_id,item_key) VALUES ('${pa.id}','amber-ribbon'),('${pb.id}','blue-ribbon')`,
    );
    async function check(page, profile, item) {
      const r = await read(page, "session/guest", "POST");
      expect(r.status).toBe(200);
      expect(r.data).toEqual(profile);
      expect((await read(page, "profile")).data).toEqual(profile);
      const inv = await read(page, "profile/inventory");
      expect(inv.status).toBe(200);
      expect(inv.data.items.map((x) => x.key)).toEqual([item]);
    }
    await Promise.all([
      check(a, pa, "amber-ribbon"),
      check(b, pb, "blue-ribbon"),
    ]);
    expect((await read(a, "profile/inventory?profileId=" + pb.id)).status).toBe(
      400,
    );
    await stop();
    stop = await start();
    await Promise.all([
      check(a, pa, "amber-ribbon"),
      check(b, pb, "blue-ribbon"),
    ]);
    expect(sql("SELECT count(*) FROM guest_profiles")).toBe("2");
    expect(
      sql(
        "SELECT count(*) FROM guest_sessions WHERE octet_length(token_hash)=32",
      ),
    ).toBe("2");
    sql(
      `UPDATE guest_sessions SET revoked_at=now() WHERE profile_id='${pa.id}'; UPDATE guest_sessions SET expires_at=now()-interval '1 second' WHERE profile_id='${pb.id}'`,
    );
    for (const page of [a, b]) {
      expect((await read(page, "profile")).status).toBe(401);
      expect((await read(page, "session/guest", "POST")).status).toBe(401);
    }
    expect(sql("SELECT count(*) FROM guest_profiles")).toBe("2");
    await info.attach("Guest acceptance", {
      contentType: "application/json",
      body: JSON.stringify({
        browsers: 2,
        distinctProfiles: 2,
        foreignSelector: 400,
        apiProcessRestarts: 1,
        persistedItems: 2,
        revokedOrExpired: 401,
      }),
    });
    await Promise.all([alice.close(), bob.close()]);
  } finally {
    await stop();
  }
});
