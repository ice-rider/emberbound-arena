import { expect, it } from "vitest";
import { inspect } from "../scripts/check-fsd.mjs";

it.each([
  [
    "engine/battle.ts",
    'import type { Foo } from "../entities/party/index.js";',
    "higher",
  ],
  [
    "shared/routes.ts",
    'export { battle } from "../pages/battle/index.js";',
    "higher",
  ],
  ["pages/camp/index.ts", 'await import("../battle/index.js");', "peer slices"],
  [
    "app/main.ts",
    'type X = import("../features/formation/model.js").X;',
    "public API",
  ],
  ["features/formation/index.ts", "await import(dynamicPath);", "computed"],
  ["widgets/atlas/index.ts", 'import x from "@/pages/battle";', "relative"],
  [
    "pages/camp/index.ts",
    'import x from "../../../contracts/foo.js";',
    "outside",
  ],
])("rejects forbidden dependency in %s", (source, code, reason) => {
  expect(inspect(source, code)).toHaveLength(1);
  expect(inspect(source, code)[0]).toContain(reason);
});

it("accepts a type-only public API dependency to a lower layer", () => {
  expect(
    inspect(
      "widgets/atlas/index.ts",
      'import type { Scout } from "../../entities/party/index.js";',
    ),
  ).toEqual([]);
});
