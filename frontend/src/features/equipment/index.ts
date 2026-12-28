export interface Equipped {
  slot: string;
  instanceId: string;
  definitionId: string;
  definitionVersion: string;
}
export interface Item extends Omit<Equipped, "slot"> {
  equippedBy?: string;
  sourceNode: string;
}
export interface Offer {
  fromRank: number;
  toRank: number;
  minLevel: number;
  copiesRequired: number;
  remainingCopies: number | null;
  openedSlots: string[];
  canConfirm: boolean;
  quote: string;
}
export interface Hero {
  heroId: string;
  level: number;
  rank: number;
  copies: number;
  revision: number;
  items: Equipped[];
  next: Offer | null;
}
export interface Snapshot {
  equipmentVersion: string;
  heroes: Hero[];
  items: Item[];
  starterCopyChoice: { available: boolean; chosenHero?: string };
}
export interface Def {
  id: string;
  name: string;
  slot: string;
  bps: Record<string, number>;
  minRank: number;
  classes: string[];
}
export interface Rules {
  equipmentVersion: string;
  slots: string[];
  items: Def[];
  capsBps: Record<string, [number, number]>;
  ranks: { rank: number; openedSlots: string[] }[];
  classes: Record<string, string[]>;
  starterCopyChoice: { eligibleHeroIds: string[] };
  heroes: { heroId: string; role: string; name: string }[];
}
export type Command =
  | {
      route: "equip";
      intent: {
        heroId: string;
        slot: string;
        instanceId: string | null;
        expectedRevision: number;
      };
    }
  | { route: "ascend"; intent: { heroId: string; quote: string } }
  | { route: "starter-copy"; intent: { heroId: string } };
export type Envelope = Command & { owner: string; key: string };
const endpoint = "/api/v1/profile/equipment";
export class Failure extends Error {
  constructor(
    public status: number,
    public code: string,
  ) {
    super(code);
  }
}
// A proxy page or unknown 4xx is not an authoritative rejection of this exact intent.
const terminal: Record<number, readonly string[]> = {
  400: ["invalid_request", "invalid_idempotency_key"],
  404: ["resource_not_owned"],
  409: [
    "idempotency_conflict",
    "item_in_use",
    "recipe_unavailable",
    "choice_unavailable",
  ],
  412: ["stale_inventory"],
  422: ["incompatible_item"],
};
export function uncertain(e: unknown) {
  return !(e instanceof Failure) || !terminal[e.status]?.includes(e.code);
}
async function checked(response: Response): Promise<Snapshot> {
  if (!response.ok) {
    const body = await response.json().catch(() => null);
    throw new Failure(response.status, body?.error?.code ?? "unknown");
  }
  const body: Snapshot = await response.json();
  if (
    body.equipmentVersion !== "equipment.v1" ||
    !Array.isArray(body.heroes) ||
    !Array.isArray(body.items) ||
    !body.starterCopyChoice
  )
    throw Error("Неподдерживаемая версия снаряжения");
  return body;
}
export async function read(owner: string) {
  return checked(
    await fetch(endpoint, {
      cache: "no-store",
      credentials: "same-origin",
      headers: { "X-Expected-Profile": owner },
    }),
  );
}
export async function post(p: Envelope) {
  return checked(
    await fetch(endpoint + "/" + p.route, {
      method: "POST",
      cache: "no-store",
      credentials: "same-origin",
      headers: {
        "Content-Type": "application/json",
        "X-Expected-Profile": p.owner,
        "Idempotency-Key": p.key,
      },
      body: JSON.stringify(p.intent),
    }),
  );
}
export const slotNames: Record<string, string> = {
  grip: "Хват",
  mantle: "Мантия",
  stride: "Шаг",
  seal: "Печать",
};
export const statNames: Record<string, string> = {
  attack: "Атака",
  intervalTicks: "Интервал атак",
  hp: "Здоровье",
  defense: "Броня",
  resistance: "Стойкость",
};
const storeKey = (owner: string) => "ember:equipment:v1:" + owner;
// Exclusive lock makes read/compare/write atomic across tabs. Fail closed if durable storage is unavailable.
export function current(owner: string): Envelope | null {
  const raw = localStorage.getItem(storeKey(owner));
  if (!raw) return null;
  const p = JSON.parse(raw) as Envelope;
  if (
    p.owner !== owner ||
    !p.key ||
    !["equip", "ascend", "starter-copy"].includes(p.route) ||
    !p.intent?.heroId
  )
    throw Error("Повреждена запись операции");
  return p;
}
export async function record(
  owner: string,
  command: Command,
): Promise<Envelope> {
  return navigator.locks.request(storeKey(owner), () => {
    if (current(owner)) throw Error("Сначала проверь предыдущую операцию");
    const p = { owner, key: crypto.randomUUID(), ...command };
    localStorage.setItem(storeKey(owner), JSON.stringify(p));
    return p;
  });
}
export async function settle(p: Envelope) {
  await navigator.locks.request(storeKey(p.owner), () => {
    const active = current(p.owner);
    if (active && JSON.stringify(active) === JSON.stringify(p))
      localStorage.removeItem(storeKey(p.owner));
  });
}
export function restriction(r: Rules, h: Hero, item: Item): string {
  const d = r.items.find((x) => x.id === item.definitionId);
  if (!d || item.definitionVersion !== r.equipmentVersion)
    return "Неизвестная версия предмета";
  if (item.equippedBy && item.equippedBy !== h.heroId)
    return "У другого героя: сначала сними предмет";
  if (
    h.rank < d.minRank ||
    !r.ranks.find((x) => x.rank === h.rank)?.openedSlots.includes(d.slot)
  )
    return "Недоступно на этом ранге";
  const role = r.heroes.find((x) => x.heroId === h.heroId)?.role;
  if (!role || !d.classes.some((c) => r.classes[c]?.includes(role)))
    return "Не подходит классу героя";
  return "";
}
// Enforce catalog caps across the entire loadout, not just individual item bonuses.
export function compare(
  r: Rules,
  h: Hero,
  slot: string,
  next: Def | undefined,
) {
  const base = h.items
    .filter((x) => x.slot !== slot)
    .map((i) => r.items.find((d) => d.id === i.definitionId));
  const old = r.items.find(
    (d) => d.id === h.items.find((x) => x.slot === slot)?.definitionId,
  );
  return Object.entries(r.capsBps).flatMap(([stat, [min, max]]) => {
    const rest = base.reduce((sum, d) => sum + (d?.bps[stat] ?? 0), 0),
      bound = (v: number) => Math.max(min, Math.min(max, v));
    const before = bound(rest + (old?.bps[stat] ?? 0)),
      after = bound(rest + (next?.bps[stat] ?? 0));
    return before !== after ? [{ stat, before, after }] : [];
  });
}
