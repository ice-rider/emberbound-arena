// Original line engravings in the salt-port workshop's field journal. Empty slots have no item icon.
const cuts: Record<string, string> = {
  "slot-grip": "M15 54l40-40m-30 36 8 8m5-25-3 15",
  "slot-mantle": "M10 28l16-12 9 10 9-10 16 12-9 30-16 5-16-5z",
  "slot-stride": "M22 13h20v32l13 7 3 10H15l1-15z",
  "slot-seal": "M15 25l20-13 20 13v25L35 62 15 50zM23 33h24v13H23z",
  "cadence-reed":
    "M12 61Q33 41 52 12Q53 32 22 58ZM26 51L49 19M33 35Q20 24 28 16Q37 24 36 32M39 29Q54 31 58 22Q48 20 39 29M18 57l5 4",
  "impact-spindle":
    "M12 59L57 13M21 45l8 8m-6-12 10 10M32 29l13 13 7-6-14-14zM38 22l6-6 14 13-6 7M43 32l7-7",
  "braced-loop":
    "M17 56Q2 35 25 17Q48 2 58 25Q63 43 41 58Q26 69 17 56ZM20 49Q30 27 50 21M17 41l10 11 15-12-10-12zM35 32l12 11M39 27l13 12",
  "ballast-loop":
    "M14 48Q9 28 30 17Q51 7 56 24Q63 40 43 52M21 45Q14 31 33 23Q49 15 50 28Q51 38 39 44M22 43l18-6 10 17-17 10-14-14zM26 48l6 8 11-6",
  "chalk-mantle":
    "M9 34l13-16 12 3 12-6 16 15-8 26-19 6-20-10zM23 18l11 16 12-19M14 43l18 11 23-8M35 34v18",
  "tide-lining":
    "M10 31l13-15 12 5 13-6 14 15-12 28-21 4-14-12zM24 17q1 23 24-1M16 40q12-8 19 2t20-3M18 48q10-8 17 2t17-3",
  "keel-heel":
    "M23 12l18 2-1 25 14 7 6 9-9 5-27-5-9 2-3-7 11-12zM15 49l37 6M25 25l13 3M25 31l12 2",
  "hollow-last":
    "M22 14l18-4 4 25 13 9 2 10-24 7-19-2-2-7 10-13zM19 54l30-4M25 20l11-2 2 14-10 2z",
  "silt-imprint":
    "M16 29l19-15 20 13-1 23-17 11-22-12zM19 32l17 11 16-13M36 43v14M24 25l10 7 11-7M20 41l9 5",
  "split-imprint":
    "M14 27l19-14 3 12-6 8 6 6-6 14-15-8zM40 17l16 11-1 20-20 13 8-20-7-8 6-7z",
};
export function engraving(id: string | undefined) {
  const ns = "http://www.w3.org/2000/svg",
    s = document.createElementNS(ns, "svg");
  s.setAttribute("viewBox", "0 0 70 70");
  s.setAttribute("aria-hidden", "true");
  s.classList.add("eq-engraving");
  const p = document.createElementNS(ns, "path");
  p.setAttribute("d", (id && cuts[id]) || "M18 47l17-28 17 28zM28 42h14");
  p.setAttribute("stroke", "currentColor");
  p.setAttribute("stroke-width", "1.8");
  p.setAttribute("stroke-linejoin", "round");
  p.setAttribute("stroke-linecap", "round");
  p.setAttribute("fill", "none");
  s.append(p);
  return s;
}
