import {
  getPartySession,
  createFormation,
} from "../features/formation/index.js";
import { shoalHeroes } from "../entities/party/index.js";
import { enter, readMap } from "../features/campaign/index.js";
import { loadFrames } from "../entities/hero-art/index.js";
type State = Awaited<ReturnType<typeof getPartySession>>;
let previous: { owner: string; ids: string; state: State } | undefined;
export async function nativeParty(
  base: State,
  frames: Awaited<ReturnType<typeof loadFrames>>,
  signal: AbortSignal,
  display: "deployed" | "all-owned" = "deployed",
) {
  const owner = await enter(),
    map = await readMap(owner),
    owned = new Set(map.heroes.map((h) => h.heroId));
  const ids = [...owned].sort().join("/");
  const extra = [...owned].some(
    (id) => !base.catalog.heroes.some((h) => h.heroId === id),
  );
  const recruits = extra ? await shoalHeroes() : [];
  signal.throwIfAborted();
  if (previous?.owner !== owner || previous.ids !== ids) {
    const catalog = {
      ...base.catalog,
      heroes: [...base.catalog.heroes, ...recruits].filter((h) =>
        owned.has(h.heroId),
      ),
    };
    const squad = createFormation(catalog);
    if (previous?.owner === owner) {
      squad.selectEncounter(previous.state.squad.encounter().encounterId);
      previous.state.squad
        .members()
        .forEach((h, i) => squad.deploy(h.heroId, i));
    }
    previous = { owner, ids, state: { catalog, squad } };
  }
  // Ownership is not a request for artwork. A returning player can own recruits
  // without fielding any; only the full formation editor displays those reserves.
  const state = previous.state;
  const showRecruits =
    display === "all-owned"
      ? extra
      : state.squad
          .members()
          .some((h) => recruits.some((r) => r.heroId === h.heroId));
  const art = showRecruits ? await loadFrames("shoal-v1") : undefined;
  signal.throwIfAborted();
  const use = (id: string) =>
    art && recruits.some((h) => h.heroId === id) ? art : frames;
  return {
    owner,
    map,
    state,
    frames: {
      portrait: (id: string) => use(id).portrait(id),
      sprite: (id: string) => use(id).sprite(id),
    },
  };
}
