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
) {
  const owner = await enter(),
    map = await readMap(owner),
    owned = new Set(map.heroes.map((h) => h.heroId));
  const ids = [...owned].sort().join("/");
  const extra = [...owned].some(
    (id) => !base.catalog.heroes.some((h) => h.heroId === id),
  );
  const recruits = extra ? await shoalHeroes() : [];
  const art = extra ? await loadFrames("shoal-v1") : undefined;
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
  const use = (id: string) =>
    art && recruits.some((h) => h.heroId === id) ? art : frames;
  return {
    owner,
    map,
    state: previous.state,
    frames: {
      portrait: (id: string) => use(id).portrait(id),
      sprite: (id: string) => use(id).sprite(id),
    },
  };
}
