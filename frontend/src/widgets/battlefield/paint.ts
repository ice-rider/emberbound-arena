import {
  Replay,
  type Fighter,
  type BattleEvent,
} from "../../engine/battle/replay.js";
import type { Art } from "./assets.js";

interface Place {
  x: number;
  y: number;
  size: number;
}
const layout = [
  [0.35, 0.5],
  [0.37, 0.7],
  [0.14, 0.4],
  [0.17, 0.6],
  [0.13, 0.8],
] as const;
export function place(f: Fighter, w: number, h: number): Place {
  const [col, row] = layout[f.slot - 1]!;
  // A walkable stage, rather than ten fixed cards. Limit the lateral gap on widescreen.
  const floorWidth = Math.min(w, h * 1.03);
  const x =
    w / 2 + ((f.side === "attacker" ? col : 1 - col) - 0.5) * floorWidth;
  return {
    x,
    y: row * h,
    size: Math.min(floorWidth * 0.246, h * 0.18) * (0.84 + row * 0.28),
  };
}
function motion(events: BattleEvent[], id: string, r: Replay) {
  let targetId: string | undefined;
  let hit = Infinity,
    cast = Infinity,
    ko = Infinity;
  for (const e of events) {
    const age = r.time - e.tick * r.result.tickMs;
    if (e.kind === "cast" && e.actor === id) {
      cast = age;
      targetId = e.targets[0];
    } else if (e.kind === "damage" && e.target === id) hit = age;
    else if (e.kind === "defeat" && e.target === id) ko = age;
  }
  return { hit, cast, ko, targetId };
}
function wash(
  c: CanvasRenderingContext2D,
  x: number,
  y: number,
  radius: number,
  color: string,
) {
  const gradient = c.createRadialGradient(x, y, 0, x, y, radius);
  gradient.addColorStop(0, color);
  gradient.addColorStop(1, "transparent");
  c.fillStyle = gradient;
  c.fillRect(x - radius, y - radius, 2 * radius, 2 * radius);
}
function meters(
  c: CanvasRenderingContext2D,
  f: Fighter,
  x: number,
  y: number,
  s: number,
) {
  const width = Math.max(22, s * 0.48),
    height = Math.max(3, s * 0.042);
  c.save();
  c.translate(Math.round(x - width / 2), Math.round(y));
  c.fillStyle = "#151922";
  c.fillRect(-1, -1, width + 2, height + 5);
  c.fillStyle = f.side === "attacker" ? "#87e2bc" : "#fc8d7f";
  c.fillRect(0, 0, width * (f.hp / f.maxHp), height);
  c.fillStyle = "#e7b864";
  c.fillRect(0, height + 1, width * (f.energy / f.maxEnergy), 2);
  c.restore();
}
const scenery = new WeakMap<
  HTMLImageElement,
  { w: number; h: number; surface: HTMLCanvasElement }
>();
/** Keep the roofline and the fighting floor visible in both orientations. Decorative wings
 * extend the portrait illustration on desktop, without cropping away its entire skyline. */
function sceneryLayer(image: HTMLImageElement, width: number, height: number) {
  const w = Math.ceil(width),
    h = Math.ceil(height),
    prior = scenery.get(image);
  if (prior?.w === w && prior.h === h) return prior.surface;
  const surface = document.createElement("canvas");
  surface.width = w;
  surface.height = h;
  const c = surface.getContext("2d")!;
  // At desktop widths prefer a middle crop around the horizon to mirrored margins.
  // Limit cropping so the aqueduct skyline and the ground both remain in frame.
  const sourceAspect = image.width / image.height,
    ratio = w / h;
  if (ratio > sourceAspect) {
    const srcH = Math.min(
      image.height,
      Math.max(image.width / ratio, image.height * 0.53),
    );
    const top = (image.height - srcH) * 0.355;
    c.drawImage(image, 0, top, image.width, srcH, 0, 0, w, h);
  } else {
    const srcW = image.height * ratio;
    c.drawImage(
      image,
      (image.width - srcW) / 2,
      0,
      srcW,
      image.height,
      0,
      0,
      w,
      h,
    );
  }
  if (ratio > 1) {
    const sides = c.createLinearGradient(0, 0, w, 0);
    sides.addColorStop(0, "#101a23a6");
    sides.addColorStop(0.26, "transparent");
    sides.addColorStop(0.74, "transparent");
    sides.addColorStop(1, "#101a23a6");
    c.fillStyle = sides;
    c.fillRect(0, 0, w, h);
  }
  const shade = c.createLinearGradient(0, 0, 0, h);
  shade.addColorStop(0, "#101a28ac");
  shade.addColorStop(0.24, "transparent");
  shade.addColorStop(0.83, "transparent");
  shade.addColorStop(1, "#081115e8");
  c.fillStyle = shade;
  c.fillRect(0, 0, w, h);
  scenery.set(image, { w, h, surface });
  return surface;
}
export function paintBattle(
  c: CanvasRenderingContext2D,
  w: number,
  h: number,
  r: Replay,
  a: Art,
  selected?: string,
) {
  const m = a.manifest;
  c.drawImage(sceneryLayer(a.arena, w, h), 0, 0, w, h);
  const recent = r.recent(850);
  const figures = [...r.units.values()]
    .map((f) => ({ f, p: place(f, w, h) }))
    .sort((a, b) => a.p.y - b.p.y);
  for (const { f, p } of figures) {
    c.save();
    c.fillStyle = "#08111779";
    c.beginPath();
    c.ellipse(p.x, p.y + 1, p.size * 0.26, p.size * 0.069, 0, 0, 2 * Math.PI);
    c.fill();
    c.restore();
    if (selected === f.fighterId) {
      c.save();
      c.strokeStyle = "#f1cc86";
      c.lineWidth = 1.6;
      c.beginPath();
      c.ellipse(p.x, p.y + 1, p.size * 0.3, p.size * 0.085, 0, 0, Math.PI * 2);
      c.stroke();
      c.restore();
    }
    const sprite = m.heroes[f.heroId];
    if (!sprite) throw Error("Нет графики героя: " + f.heroId);
    const dir = f.side === "attacker" ? 1 : -1;
    const { cast, hit, ko, targetId } = motion(recent, f.fighterId, r),
      dead = r.defeated.has(f.fighterId);
    const phase = r.time * 0.0033 + f.slot * 1.9 + (dir > 0 ? 0 : 1.3);
    const pose = dead
      ? "ko"
      : hit < 140
        ? "hit"
        : cast < 100
          ? "windup"
          : cast < 275
            ? "attack"
            : cast < 480
              ? "recover"
              : Math.sin(phase) > 0
                ? "breathe"
                : "idle";
    const recipient = targetId ? r.units.get(targetId) : undefined;
    const dest = recipient ? place(recipient, w, h) : p;
    const melee = f.heroId === "orra" || f.heroId === "brannoc";
    const bump =
      dead || cast >= 460
        ? 0
        : Math.sin(Math.PI * Math.min(1, cast / 460)) ** 2;
    const dx =
      bump *
      (melee
        ? Math.sign(dest.x - p.x) *
          Math.min(Math.abs(dest.x - p.x) * 0.7, p.size * 0.93)
        : dir * p.size * 0.15);
    const dy =
      bump *
      (melee
        ? Math.max(
            -p.size * 0.32,
            Math.min(p.size * 0.32, (dest.y - p.y) * 0.5),
          )
        : 0);
    const recoil =
      hit < 160 ? Math.sin((hit / 160) * Math.PI) * p.size * 0.06 : 0;
    const lift = dead ? 0 : Math.sin(phase) * p.size * 0.009;
    c.save();
    c.translate(p.x + dx - dir * recoil, p.y + lift + dy);
    c.scale(dir, 1);
    c.globalAlpha = dead ? Math.max(0.43, 1 - ko / 510) : 1;
    const unit = p.size / 96;
    c.drawImage(
      a.heroes,
      m.poses[pose] * 96,
      sprite.row * 96,
      96,
      96,
      -sprite.pivot[0] * unit,
      -sprite.pivot[1] * unit,
      p.size,
      p.size,
    );
    c.restore();
    if (!dead) meters(c, f, p.x, p.y - p.size * 0.91, p.size);
  }
  // The target list may contain allies; lines indicate the declared cast, not a confirmed hit.
  for (const e of recent) {
    if (e.kind !== "cast") continue;
    const age = r.time - e.tick * r.result.tickMs;
    if (age >= 370) continue;
    const actor = r.units.get(e.actor)!;
    if (actor.heroId === "orra" || actor.heroId === "brannoc") continue;
    const src = place(actor, w, h),
      dir = actor.side === "attacker" ? 1 : -1;
    const s = m.heroes[actor.heroId]!;
    const startX = src.x + (dir * (s.cast[0] - s.pivot[0]) * src.size) / 96,
      startY = src.y + ((s.cast[1] - s.pivot[1]) * src.size) / 96;
    for (const id of e.targets) {
      const target = r.units.get(id)!;
      if (target === actor) continue;
      const end = place(target, w, h),
        endY = end.y - end.size * 0.45;
      const travel = Math.min(1, age / 280),
        peak = Math.min(35, Math.abs(end.x - startX) * 0.12);
      const project = (t: number) => ({
        x: startX + (end.x - startX) * t,
        y: startY + (endY - startY) * t - 4 * t * (1 - t) * peak,
      });
      const head = project(travel);
      c.save();
      c.globalAlpha = Math.max(0, 1 - Math.max(0, age - 250) / 120);
      const friendly = actor.side === target.side;
      c.strokeStyle = friendly ? "#90dfc8" : "#ffd185";
      c.lineWidth = Math.max(1.7, src.size * 0.029);
      c.lineCap = "round";
      c.beginPath();
      for (let i = 0; i < 6; i++) {
        const p = project(Math.max(0, travel - (5 - i) * 0.024));
        if (i) c.lineTo(p.x, p.y);
        else c.moveTo(p.x, p.y);
      }
      c.stroke();
      c.fillStyle = friendly ? "#dcfff0" : "#fff7dd";
      c.beginPath();
      c.arc(head.x, head.y, 2.1, 0, Math.PI * 2);
      c.fill();
      c.restore();
    }
  }
  // FX originate only in protocol events. No correlated event creates imaginary damage/control.
  for (const e of recent) {
    if (e.kind !== "damage" && e.kind !== "heal" && e.kind !== "cast") continue;
    const age = r.time - e.tick * r.result.tickMs,
      duration = e.kind === "cast" ? 340 : 610;
    if (age >= duration) continue;
    const target = r.units.get(e.kind === "cast" ? e.actor : e.target)!;
    const p = place(target, w, h),
      t = age / duration,
      y = p.y - p.size * 0.42;
    const fxName =
      e.kind === "damage" ? "impact" : e.kind === "heal" ? "heal" : "magic";
    const sprite = m.effects[fxName];
    c.save();
    if (sprite) {
      const fxSize = p.size * (0.45 + 0.32 * t);
      c.globalAlpha = 1 - t;
      c.drawImage(
        a.fx,
        Math.floor(t * sprite.frames) * 64,
        sprite.row * 64,
        64,
        64,
        p.x - fxSize / 2,
        y - fxSize / 2,
        fxSize,
        fxSize,
      );
    }
    if (e.kind !== "cast") {
      const heal = e.kind === "heal",
        txt = (heal ? "+" : "−") + e.amount;
      c.globalAlpha = Math.min(1, (1 - t) * 3);
      c.textAlign = "center";
      c.font = "bold " + Math.max(14, p.size * 0.2) + "px Georgia, serif";
      c.lineWidth = 3;
      c.strokeStyle = "#172426";
      const ty = y - p.size * (0.36 + t * 0.35);
      c.strokeText(txt, p.x, ty);
      c.fillStyle = heal ? "#b6f5c2" : "#fff0c3";
      c.fillText(txt, p.x, ty);
    } else if (t < 0.5) wash(c, p.x, y, p.size * 0.32, "#fbdc9844");
    c.restore();
  }
}
