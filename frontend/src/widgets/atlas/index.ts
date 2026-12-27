import { requireElement } from "../../shared/element.js";
import type { AtlasEntry } from "../../shared/page.js";
import type { Scout } from "../../entities/party/index.js";

export function renderEntry(
  host: HTMLElement,
  entry: AtlasEntry,
  party: readonly Scout[],
) {
  // All markup comes from bundled original content; never inject player/server text.
  host.innerHTML = `<div class="plate"><img src="./art/${entry.scene}.svg" alt=""><span class="plate-no">АТЛАС · 0${["camp", "battle", "formation"].indexOf(entry.scene) + 1}</span></div>
    <section class="leaf" aria-labelledby="screen-title"><p class="eyebrow">ЛИСТ ПЕРВЫЙ <i></i> ${entry.chapter}</p>
    <h1 id="screen-title" tabindex="-1">${entry.title}</h1><p class="place">${entry.location}</p>
    <p class="story">${entry.description}</p><div id="roster"></div><button id="action" type="button">${entry.action}<b aria-hidden="true"> →</b></button></section>`;
  if (entry.scene === "formation") renderParty(host, party);
}

export function renderParty(host: HTMLElement, party: readonly Scout[]) {
  const box = requireElement<HTMLElement>(host, "#roster");
  const list = document.createElement("ol");
  list.setAttribute("aria-label", "Порядок отряда");
  list.className = "party";
  for (const [index, scout] of party.entries()) {
    const row = document.createElement("li");
    const role = document.createElement("small");
    role.textContent = scout.role;
    row.append(String(index + 1).padStart(2, "0") + " · " + scout.name, role);
    list.append(row);
  }
  box.replaceChildren(list);
}
