import { expect, it } from "vitest";
import {
  CompletedCache,
  readPackIndex,
  selectedPacks,
} from "../src/widgets/battlefield/atlas-cache.ts";
it("plans only encounter participants' packs, including mixed or entirely non-starter encounters", () => {
  const idx = readPackIndex({
    version: 1,
    packs: { v1: ["a", "b"], "extra-v1": ["c"], "other-v1": ["d"] },
  });
  expect(selectedPacks(idx, ["b", "a", "b"])).toEqual(["v1"]);
  expect(selectedPacks(idx, ["c", "d", "c"])).toEqual(["extra-v1", "other-v1"]);
  expect(() => selectedPacks(idx, ["typo"])).toThrow();
  expect(() => readPackIndex({ version: 2, packs: {} })).toThrow();
  expect(() =>
    readPackIndex({ version: 1, packs: { v1: ["a"], v2: ["a"] } }),
  ).toThrow();
  expect(() =>
    readPackIndex({ version: 1, packs: { "../x": ["a"] } }),
  ).toThrow();
});
it("an aborted consumer cannot overwrite a retry, even if its decode finishes late", async () => {
  const cache = new CompletedCache(),
    url = new URL("https://atlas.test/v1"),
    dead = new AbortController();
  let resolveFirst;
  const late = cache.get(
    url,
    dead.signal,
    () => new Promise((r) => (resolveFirst = r)),
  );
  dead.abort();
  expect(await cache.get(url, undefined, async () => "fresh")).toBe("fresh");
  resolveFirst("stale");
  await expect(late).rejects.toMatchObject({ name: "AbortError" });
  expect(
    await cache.get(url, undefined, () => {
      throw Error("unexpected request");
    }),
  ).toBe("fresh");
  await expect(
    cache.get(url, dead.signal, () => "wrong"),
  ).rejects.toMatchObject({ name: "AbortError" });
});
