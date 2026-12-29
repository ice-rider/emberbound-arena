import {
  Replay,
  type Fighter,
  type BattleEvent,
  type Position,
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
export function place(
  f: Fighter,
  w: number,
  h: number,
  position?: Position,
): Place {
  if (f.position) {
    const grid = position ?? f.position,
      floor = Math.min(w, h * 1.35),
      row = 0.35 + grid.y * 0.07 + (grid.x - 6) * 0.008;
    return {
      x:
        w / 2 +
        (grid.x / 12 - 0.5) * floor * 0.73 +
        (grid.y - 3) * Math.min(1.7, floor * 0.004),
      y: h * row,
      size: Math.min(floor * 0.245, h * 0.16) * (0.8 + row * 0.36),
    };
  }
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
export function fighterPlace(f: Fighter, w: number, h: number, r: Replay) {
  return place(f, w, h, r.displayPosition(f.fighterId));
}
function motion(events: BattleEvent[], id: string, r: Replay) {
  const last = r.casts.get(id);
  const targetId = last?.targets[0],
    tickMs = r.result.tickMs;
  const windup =
    last?.windupTicks !== undefined ? last.windupTicks * tickMs : 100;
  const recovery =
    last?.recoveryTicks !== undefined ? last.recoveryTicks * tickMs : 380;
  const cast = last ? r.time - last.tick * tickMs : Infinity;
  let hit = Infinity,
    ko = Infinity;
  for (const e of events) {
    const age = r.time - e.tick * r.result.tickMs;
    if (e.kind === "damage" && e.target === id) hit = age;
    else if (e.kind === "defeat" && e.target === id) ko = age;
  }
  return { hit, cast, ko, targetId, windup, recovery };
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
  shield: number,
  controlled: boolean,
) {
  const width = Math.max(22, s * 0.48),
    height = Math.max(3, s * 0.042);
  c.save();
  c.translate(Math.round(x - width / 2), Math.round(y));
  c.fillStyle = "#151922";
  c.fillRect(-1, -1, width + 2, height + 5);
  // Same luminance across teams: shape alone must identify an ally or opponent.
  c.save();
  c.translate(-5.5, height / 2);
  if (f.side === "defender") c.rotate(Math.PI / 4);
  c.fillStyle = "#f4ead6";
  c.strokeStyle = "#151922";
  c.lineWidth = 1.4;
  c.fillRect(-2.6, -2.6, 5.2, 5.2);
  c.strokeRect(-2.6, -2.6, 5.2, 5.2);
  c.restore();
  c.fillStyle = f.side === "attacker" ? "#87e2bc" : "#fc8d7f";
  c.fillRect(0, 0, width * (f.hp / f.maxHp), height);
  c.fillStyle = "#e7b864";
  c.fillRect(0, height + 1, width * (f.energy / f.maxEnergy), 2);
  if (shield) {
    c.fillStyle = "#a5d6ff";
    c.fillRect(0, -3, width * Math.min(shield / f.maxHp, 1), 2);
  }
  if (controlled) {
    c.fillStyle = "#d4abff";
    c.beginPath();
    c.arc(width + 4, height / 2, 2.4, 0, Math.PI * 2);
    c.fill();
  }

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
  // A proportional crop keeps the original scenery undistorted at desktop ratios.
  // Center around the lower aqueduct and clear ground used by the true battle positions.
  const sourceAspect = image.width / image.height,
    ratio = w / h;
  if (ratio > sourceAspect) {
    const srcH = Math.min(image.height, image.width / ratio);
    const top = (image.height - srcH) * 0.43;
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
  signatures: ReadonlySet<string> = new Set(),
) {
  const m = a.manifest;
  c.drawImage(sceneryLayer(a.arena, w, h), 0, 0, w, h);
  const recent = r.recent(850);
  const figures = [...r.units.values()]
    .map((f) => ({ f, p: fighterPlace(f, w, h, r) }))
    .sort((a, b) => a.p.y - b.p.y);
  const bars: { f: Fighter; p: Place; shield: number; controlled: boolean }[] =
    [];
  // KO silhouettes are drawn first so a living fighter is never hidden behind a corpse.
  figures.sort(
    (a, b) =>
      Number(r.defeated.has(b.f.fighterId)) -
        Number(r.defeated.has(a.f.fighterId)) || a.p.y - b.p.y,
  );
  for (const { f, p } of figures) {
    const { cast, hit, ko, targetId, windup, recovery } = motion(
        recent,
        f.fighterId,
        r,
      ),
      dead = r.defeated.has(f.fighterId);
    const opacity = dead ? Math.max(0, 1 - ko / 510) : 1;
    if (!opacity) continue;
    c.save();
    c.globalAlpha = opacity;
    c.fillStyle = "#08111779";
    c.beginPath();
    c.ellipse(p.x, p.y + 1, p.size * 0.26, p.size * 0.069, 0, 0, 2 * Math.PI);
    c.fill();
    c.restore();
    if (!dead && selected === f.fighterId) {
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
    const recipientId = r.casts.get(f.fighterId)?.targets[0];
    const recipientUnit = recipientId ? r.units.get(recipientId) : undefined;
    const destX = recipientUnit ? fighterPlace(recipientUnit, w, h, r).x : p.x;
    const dir =
      recipientUnit && Math.abs(destX - p.x) > 1
        ? Math.sign(destX - p.x)
        : f.side === "attacker"
          ? 1
          : -1;
    const phase = r.time * 0.0033 + f.slot * 1.9 + (dir > 0 ? 0 : 1.3);
    const pose = dead
      ? "ko"
      : hit < 140
        ? "hit"
        : cast < windup
          ? "windup"
          : cast < windup + Math.min(180, recovery * 0.44)
            ? "attack"
            : cast < windup + recovery
              ? "recover"
              : Math.sin(phase) > 0
                ? "breathe"
                : "idle";
    const recipient = targetId ? r.units.get(targetId) : undefined;
    const dest = recipient ? fighterPlace(recipient, w, h, r) : p;
    const melee =
      f.heroId === "orra" || f.heroId === "brannoc" || f.heroId === "avren";
    const bump =
      dead || cast < windup || cast >= windup + 200
        ? 0
        : Math.sin(Math.PI * Math.min(1, (cast - windup) / 200)) ** 2;
    const dx =
      bump *
      (melee
        ? Math.sign(dest.x - p.x) *
          Math.min(
            Math.abs(dest.x - p.x) * 0.7,
            p.size * (f.position?.x === undefined ? 0.93 : 0.19),
          )
        : dir * p.size * 0.07);
    const dy =
      bump *
      (melee
        ? Math.max(
            -p.size * 0.16,
            Math.min(p.size * 0.16, (dest.y - p.y) * 0.5),
          )
        : 0);
    const recoil =
      hit < 160 ? Math.sin((hit / 160) * Math.PI) * p.size * 0.06 : 0;
    const movement = r.moves.get(f.fighterId),
      moving =
        movement &&
        r.time - movement.tick * r.result.tickMs < r.result.tickMs * 4;
    const lift = dead
      ? 0
      : moving
        ? Math.sin(phase * 5) * p.size * 0.02
        : Math.sin(phase) * p.size * 0.009;
    c.save();
    c.translate(p.x + dx - dir * recoil, p.y + lift + dy);
    c.scale(dir, 1);
    c.globalAlpha = opacity;
    const unit = p.size / m.heroCell;
    c.drawImage(
      a.sheetFor(f.heroId).heroes,
      m.poses[pose] * m.heroCell,
      sprite.row * m.heroCell,
      m.heroCell,
      m.heroCell,
      -sprite.pivot[0] * unit,
      -sprite.pivot[1] * unit,
      p.size,
      p.size,
    );
    c.restore();
    if (!dead) {
      const effects = r.effects.get(f.fighterId);
      if (effects?.shield) {
        c.save();
        c.strokeStyle = "#99d5ffbc";
        c.lineWidth = 1.6;
        c.beginPath();
        c.ellipse(
          p.x,
          p.y - p.size * 0.48,
          p.size * 0.3,
          p.size * 0.4,
          0,
          Math.PI * 0.98,
          Math.PI * 2.15,
        );
        c.stroke();
        c.restore();
      }
      if (effects?.control) {
        c.save();
        c.strokeStyle = "#c6a9f6";
        c.lineWidth = 1.1;
        c.setLineDash([2, 4]);
        c.beginPath();
        c.ellipse(
          p.x,
          p.y - p.size * 0.85,
          p.size * 0.23,
          p.size * 0.07,
          0,
          0,
          Math.PI * 2,
        );
        c.stroke();
        c.restore();
      }
      bars.push({
        f,
        p,
        shield: effects?.shield ?? 0,
        controlled: !!effects?.control,
      });
    }
  }
  // The target list may contain allies; lines indicate the declared cast, not a confirmed hit.
  for (const e of r.casts.values()) {
    const age = r.time - e.tick * r.result.tickMs;
    const windup =
      e.windupTicks !== undefined ? e.windupTicks * r.result.tickMs : 280;
    if (age < windup * 0.6 || age >= windup + 90 || r.defeated.has(e.actor))
      continue;
    const actor = r.units.get(e.actor)!;
    if (
      actor.heroId === "orra" ||
      actor.heroId === "brannoc" ||
      actor.heroId === "avren"
    )
      continue;
    const src = fighterPlace(actor, w, h, r);
    const s = m.heroes[actor.heroId]!;
    const startY = src.y + ((s.cast[1] - s.pivot[1]) * src.size) / m.heroCell;
    for (const id of e.targets) {
      const target = r.units.get(id)!;
      if (target === actor) continue;
      const end = fighterPlace(target, w, h, r),
        endY = end.y - end.size * 0.45;
      const dir = Math.sign(end.x - src.x) || 1,
        startX =
          src.x + (dir * (s.cast[0] - s.pivot[0]) * src.size) / m.heroCell;
      const travel = Math.min(1, (age - windup * 0.6) / (windup * 0.4)),
        peak = Math.min(35, Math.abs(end.x - startX) * 0.12);
      const project = (t: number) => ({
        x: startX + (end.x - startX) * t,
        y: startY + (endY - startY) * t - 4 * t * (1 - t) * peak,
      });
      const head = project(travel);
      c.save();
      c.globalAlpha = Math.max(0, 1 - Math.max(0, age - windup) / 90);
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
  // Show only the latest measured value for each fighter, while drawing all protocol FX.
  const latest = new Map<string, number>();
  for (const event of recent)
    if (
      event.kind === "damage" ||
      event.kind === "heal" ||
      event.kind === "shield_absorb"
    )
      latest.set(event.target, event.seq);
  const labels: { x: number; y: number; width: number; height: number }[] = [];
  for (const e of recent) {
    if (
      e.kind !== "damage" &&
      e.kind !== "heal" &&
      e.kind !== "cast" &&
      e.kind !== "effect_applied" &&
      e.kind !== "shield_absorb"
    )
      continue;
    const special = signatures.has(e.skill);
    const age = r.time - e.tick * r.result.tickMs,
      duration = special ? 790 : e.kind === "cast" ? 340 : 610;
    if (age >= duration) continue;
    const target = r.units.get(e.kind === "cast" ? e.actor : e.target)!;
    const p = fighterPlace(target, w, h, r),
      t = age / duration,
      y = p.y - p.size * 0.42;
    const fxName =
      e.kind === "damage"
        ? "impact"
        : e.kind === "heal"
          ? "heal"
          : e.kind === "shield_absorb"
            ? "guard"
            : e.kind === "effect_applied"
              ? e.effect === "shield"
                ? "guard"
                : "control"
              : "magic";
    const sprite = m.effects[fxName];
    c.save();
    if (sprite) {
      const fxSize = p.size * (special ? 0.92 + 0.58 * t : 0.45 + 0.32 * t);
      c.globalAlpha = 1 - t;
      c.drawImage(
        a.fx,
        Math.floor(t * sprite.frames) * m.fxCell,
        sprite.row * m.fxCell,
        m.fxCell,
        m.fxCell,
        p.x - fxSize / 2,
        y - fxSize / 2,
        fxSize,
        fxSize,
      );
    }
    if (special) {
      // A visible ornamental burst is tied to actual protocol events and fades with their age.
      // No speculative hit, health change or inferred area-of-effect is added.
      const color =
        e.kind === "heal"
          ? "#9ef4bd"
          : e.kind === "effect_applied" && e.effect === "control"
            ? "#d2afff"
            : e.kind === "effect_applied" || e.kind === "shield_absorb"
              ? "#96eaff"
              : "#ffe1a0";
      const radius = p.size * (0.2 + 0.49 * t);
      c.globalAlpha = (1 - t) * 0.88;
      c.strokeStyle = color;
      c.lineWidth = Math.max(2, p.size * 0.035);
      c.lineCap = "round";
      c.beginPath();
      c.ellipse(
        p.x,
        y,
        radius,
        radius * 0.64,
        t * 1.25,
        Math.PI * 0.16,
        Math.PI * 1.65,
      );
      c.stroke();
      c.globalAlpha = (1 - t) * 0.64;
      c.lineWidth = Math.max(1, p.size * 0.022);
      for (let j = 0; j < 5; j++) {
        const angle = j * ((2 * Math.PI) / 5) + t * 0.7;
        c.beginPath();
        c.moveTo(
          p.x + Math.cos(angle) * radius * 0.72,
          y + Math.sin(angle) * radius * 0.52,
        );
        c.lineTo(
          p.x + Math.cos(angle) * radius * 1.18,
          y + Math.sin(angle) * radius * 0.84,
        );
        c.stroke();
      }
      wash(c, p.x, y, p.size * 0.45, color + "36");
    }
    if (
      e.kind === "damage" ||
      e.kind === "heal" ||
      e.kind === "shield_absorb"
    ) {
      const heal = e.kind === "heal",
        txt =
          e.kind === "shield_absorb"
            ? "◈" + e.amount
            : (heal ? "+" : "−") + e.amount;
      c.globalAlpha = Math.min(1, (1 - t) * 3);
      c.textAlign = "center";
      c.font = "bold " + Math.max(14, p.size * 0.2) + "px Georgia, serif";
      c.lineWidth = 3;
      c.strokeStyle = "#172426";
      if (latest.get(target.fighterId) !== e.seq) {
        c.restore();
        continue;
      }
      const width = c.measureText(txt).width + 6,
        height = Math.max(14, p.size * 0.2) + 4;
      const tx = Math.max(
        width / 2,
        Math.min(
          w - width / 2,
          p.x + (target.side === "attacker" ? -1 : 1) * p.size * 0.08,
        ),
      );
      let ty = y - p.size * (0.36 + t * 0.35);
      while (
        labels.some(
          (l) =>
            Math.abs(l.x - tx) < (l.width + width) / 2 &&
            Math.abs(l.y - ty) < (l.height + height) / 2,
        )
      )
        ty -= height;
      labels.push({ x: tx, y: ty, width, height });
      c.strokeText(txt, tx, ty);
      c.fillStyle =
        e.kind === "shield_absorb" ? "#b4d9ff" : heal ? "#b6f5c2" : "#fff0c3";
      c.fillText(txt, tx, ty);
    } else if (t < 0.5) wash(c, p.x, y, p.size * 0.16, "#fbdc9844");
    c.restore();
  }
  const placed: { x: number; y: number; width: number }[] = [];
  for (const { f, p, shield, controlled } of bars) {
    const width = Math.max(22, p.size * 0.48);
    let y = p.y - p.size * 0.96;
    // May share or stand in adjacent cells: keep exact bars separate with a bounded 3-layer label stack.
    for (let n = 0; n < 3; n++) {
      if (
        !placed.some(
          (q) =>
            Math.abs(q.x - p.x) < (q.width + width) / 2 + 1 &&
            Math.abs(q.y - y) < 9,
        )
      )
        break;
      y -= 10;
    }
    meters(c, f, p.x, y, p.size, shield, controlled);
    placed.push({ x: p.x, y, width });
  }
}
