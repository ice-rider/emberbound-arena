// Authenticated loopback services and a new 0700 directory for every run. Never accepts a
// database/cache URL, existing data directory, or existing service to stop.
import { execFileSync, spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { once } from "node:events";
import {
  mkdtempSync,
  readFileSync,
  writeFileSync,
  readdirSync,
  rmSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { createServer } from "node:net";
import { setTimeout as sleep } from "node:timers/promises";

export const root = resolve(import.meta.dirname, "../..");
const run = (bin, args, extra = {}) =>
  execFileSync(bin, args, {
    encoding: "utf8",
    stdio: ["pipe", "pipe", "pipe"],
    timeout: 45_000,
    ...extra,
  }).trim();
async function freePort() {
  const net = createServer();
  net.listen(0, "127.0.0.1");
  await once(net, "listening");
  const port = net.address().port;
  await new Promise((resolve) => net.close(resolve));
  return port;
}

export async function provision() {
  const dir = mkdtempSync(join(tmpdir(), "ember-cycle-"));
  const data = join(dir, "pg");
  const dbPort = String(await freePort()),
    redisPort = String(await freePort());
  const password = randomBytes(24).toString("hex");
  writeFileSync(join(dir, "pg.pass"), password + "\n", { mode: 0o600 });
  writeFileSync(
    join(dir, "redis.conf"),
    [
      "bind 127.0.0.1",
      "port " + redisPort,
      'save ""',
      "appendonly no",
      "requirepass " + password,
      "dir " + dir,
    ].join("\n") + "\n",
    { mode: 0o600 },
  );
  const pg = process.env.QA_PG_BIN || run("pg_config", ["--bindir"]);
  const sql = (statement) =>
    run(
      join(pg, "psql"),
      [
        "-XqAt",
        "-h",
        "127.0.0.1",
        "-p",
        dbPort,
        "-U",
        "fixture",
        "-d",
        "postgres",
        "-v",
        "ON_ERROR_STOP=1",
      ],
      { input: statement, env: { ...process.env, PGPASSWORD: password } },
    );
  const control = (...args) =>
    run(join(pg, "pg_ctl"), ["-D", data, "-w", "-t", "25", ...args]);
  const cache = (...args) =>
    run("redis-cli", ["-h", "127.0.0.1", "-p", redisPort, "--raw", ...args], {
      env: { ...process.env, REDISCLI_AUTH: password },
    });
  let pgAlive = false,
    redis,
    api;
  const pgStart = () => {
    control(
      "-l",
      join(dir, "pg.log"),
      "-o",
      "-h 127.0.0.1 -p " + dbPort + " -c unix_socket_directories=''",
      "start",
    );
    pgAlive = true;
  };
  const pgStop = () => {
    control("-m", "fast", "stop");
    pgAlive = false;
  };
  async function stop(proc) {
    if (!proc || proc.exitCode !== null || proc.signalCode !== null) return;
    const end = once(proc, "exit");
    proc.kill("SIGTERM");
    await end;
  }
  async function close() {
    try {
      await stop(api);
    } finally {
      try {
        await stop(redis);
      } finally {
        if (pgAlive) pgStop();
        rmSync(dir, { recursive: true, force: true });
      }
    }
  }
  try {
    run(join(pg, "initdb"), [
      "-D",
      data,
      "-U",
      "fixture",
      "--no-locale",
      "-A",
      "scram-sha-256",
      "--pwfile=" + join(dir, "pg.pass"),
      ...(process.env.QA_PG_SHARE ? ["-L", process.env.QA_PG_SHARE] : []),
    ]);
    pgStart();
    // Only the two clock functions are replaced, in this private database;
    // all data, locks, migrations, rewards and combat use production code.
    sql(`CREATE SCHEMA qa_clock;
      CREATE TABLE qa_clock.instant (value timestamptz NOT NULL);
      INSERT INTO qa_clock.instant VALUES ('2026-01-02T00:00:00Z');
      CREATE FUNCTION qa_clock.clock_timestamp() RETURNS timestamptz
        LANGUAGE sql STABLE AS 'SELECT value FROM qa_clock.instant';
      CREATE FUNCTION qa_clock.now() RETURNS timestamptz
        LANGUAGE sql STABLE AS 'SELECT value FROM qa_clock.instant';
      ALTER DATABASE postgres SET search_path TO public,qa_clock,pg_catalog;`);
    if (
      sql(
        "SELECT clock_timestamp()=timestamptz '2026-01-02T00:00:00Z' AND now()=clock_timestamp()",
      ) !== "t"
    )
      throw Error("disposable PostgreSQL QA clock was not selected");
    for (const f of readdirSync(join(root, "backend/migrations"))
      .filter((f) => f.endsWith(".sql"))
      .sort())
      sql(readFileSync(join(root, "backend/migrations", f), "utf8"));
    redis = spawn("redis-server", [join(dir, "redis.conf")], {
      stdio: "ignore",
    });
    for (let i = 0; ; i++) {
      try {
        if (cache("PING") === "PONG") break;
      } catch {}
      if (i === 100 || redis.exitCode !== null)
        throw Error("disposable Redis did not start");
      await sleep(40);
    }
    const port = await freePort(),
      origin = "http://127.0.0.1:" + port;
    const start = async () => {
      api = spawn(
        process.env.QA_DAILY_API || join(root, "qa/out/bin/guest-api"),
        [],
        {
          cwd: join(root, "backend"),
          stdio: ["ignore", "ignore", "inherit"],
          env: {
            ...process.env,
            HTTP_ADDR: "127.0.0.1:" + port,
            DATABASE_URL:
              "postgresql://fixture@127.0.0.1:" +
              dbPort +
              "/postgres?sslmode=disable",
            PGPASSWORD: password,
            BATTLE_CATALOG_PATH: join(root, "content/catalog/v1/roster.json"),
            CAMPAIGN_CATALOG_PATH: join(
              root,
              "content/campaign/v1/campaign.json",
            ),
          },
        },
      );
      for (let i = 0; i < 100 && api.exitCode === null; i++) {
        try {
          if ((await fetch(origin + "/readyz")).ok) return;
        } catch {}
        await sleep(50);
      }
      throw Error("production API failed readiness");
    };
    await start();
    return {
      origin,
      close,
      cache,
      advance: (seconds) => {
        if (!Number.isSafeInteger(seconds) || seconds < 0)
          throw Error("invalid time step");
        sql(
          "UPDATE qa_clock.instant SET value=value+interval '1 second'*" +
            seconds,
        );
      },
      flushAndStopCache: async () => {
        if (
          cache("SET", "cycle-probe", "present") !== "OK" ||
          cache("GET", "cycle-probe") !== "present" ||
          cache("FLUSHDB", "SYNC") !== "OK" ||
          cache("DBSIZE") !== "0"
        )
          throw Error("cache flush was not observed");
        await stop(redis);
        let down = false;
        try {
          cache("PING");
        } catch {
          down = true;
        }
        if (!down) throw Error("Redis unexpectedly reachable");
      },
      restart: async () => {
        const before = sql("SELECT pg_postmaster_start_time()");
        await stop(api);
        pgStop();
        pgStart();
        if (before === sql("SELECT pg_postmaster_start_time()"))
          throw Error("PostgreSQL did not restart");
        await start();
      },
    };
  } catch (e) {
    await close();
    throw e;
  }
}
