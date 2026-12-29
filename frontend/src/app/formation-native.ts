import { nativeParty } from "./native-party.js";
import { enter } from "../features/campaign/index.js";
import { getPartySession } from "../features/formation/index.js";
import { loadFrames } from "../entities/hero-art/index.js";
import { renderFormation } from "../pages/formation/index.js";
import { selectedCampaignNode } from "../pages/campaign/index.js";

export async function nativeFormation(
  stage: HTMLElement,
  state: Awaited<ReturnType<typeof getPartySession>>,
  frames: Awaited<ReturnType<typeof loadFrames>>,
  signal: AbortSignal,
  announce: (message: string) => void,
  redraw: () => void,
) {
  const native = await nativeParty(state, frames, signal, "all-owned");
  const { owner, map } = native;
  state = native.state;
  frames = native.frames;
  if (signal.aborted) return;
  const levels = Object.fromEntries(map.heroes.map((h) => [h.heroId, h.level]));
  const node =
    map.nodes.find((n) => n.id === selectedCampaignNode()) ??
    map.nodes.find((n) => n.status === "available") ??
    map.nodes[0];
  let opening = false;
  renderFormation(stage, state.squad, state.catalog, frames, announce, {
    campaign: true,
    levels,
    ...(node ? { defenders: node.defenders, encounterName: node.name } : {}),
    async onHero(hero, art) {
      if (opening || signal.aborted) return;
      opening = true;
      try {
        if ((await enter()) !== owner) {
          redraw();
          return;
        }
        const { openHeroUpgrade } =
          await import("../features/hero-upgrade/index.js");
        if (signal.aborted) return;
        const close = openHeroUpgrade({
          hero,
          profileId: owner,
          portraitStyle: art.portrait(hero.heroId),
          onChanged(q) {
            levels[q.heroId] = q.level;
            const label = stage.querySelector<HTMLElement>(".muster-stat");
            if (label?.dataset.hero === q.heroId)
              label.querySelector("strong")!.textContent = String(q.level);
            for (const tile of stage.querySelectorAll<HTMLElement>(
              ".muster-pick,.muster-unit",
            )) {
              if (tile.dataset.hero !== q.heroId) continue;
              const level = tile.querySelector(".muster-level");
              if (level) level.textContent = "Ур. " + q.level;
              const badge = tile.querySelector(".muster-badge");
              if (badge) badge.textContent = hero.name + " · " + q.level;
            }
          },
          onOwnerChanged() {
            if (!signal.aborted) redraw();
          },
          onEarnCoins() {
            location.hash = "campaign";
          },
        });
        signal.addEventListener("abort", close, { once: true });
      } catch {
        if (!signal.aborted)
          announce("Не удалось открыть развитие героя. Попробуй снова.");
      } finally {
        opening = false;
      }
    },
  });
}
