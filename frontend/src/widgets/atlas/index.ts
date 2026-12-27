import type { AtlasEntry } from "../../shared/page.js";

export function renderEntry(host: HTMLElement, entry: AtlasEntry) {
  // All markup comes from bundled original content; never inject player/server text.
  host.innerHTML = `<div class="plate"><img src="./art/${entry.scene}.svg" alt=""><span class="plate-no">АТЛАС · 0${["camp", "battle", "formation"].indexOf(entry.scene) + 1}</span></div>
    <section class="leaf" aria-labelledby="screen-title"><p class="eyebrow">ЛИСТ ПЕРВЫЙ <i></i> ${entry.chapter}</p>
    <h1 id="screen-title" tabindex="-1">${entry.title}</h1><p class="place">${entry.location}</p>
    <p class="story">${entry.description}</p><button id="action" type="button">${entry.action}<b aria-hidden="true"> →</b></button></section>`;
}
