export const captions = {
  hp: "Здоровье",
  attack: "Атака",
  defense: "Броня",
  resistance: "Стойкость",
  intervalTicks: "Интервал, тики",
  rangeBands: "Дальность, ряды",
} as const;
type Stats = Record<keyof typeof captions, number>;
export interface Quote {
  heroId: string;
  progressionVersion: "progression.v1";
  level: number;
  maxLevel: number;
  stats: Stats;
  next: null | { level: number; cost: string; stats: Stats; quote: string };
  coins: string;
  canAfford: boolean;
}
const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null;
const natural = (v: unknown): v is number =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
const money = (v: unknown): v is string =>
  typeof v === "string" && /^(0|[1-9]\d{0,18})$/.test(v);
const stats = (v: unknown): v is Stats =>
  isObject(v) && Object.keys(captions).every((k) => natural(v[k]));
function valid(v: unknown, hero: string): v is Quote {
  if (
    !isObject(v) ||
    v.heroId !== hero ||
    v.progressionVersion !== "progression.v1" ||
    !natural(v.level) ||
    v.level < 1 ||
    v.maxLevel !== 10 ||
    v.level > v.maxLevel ||
    !stats(v.stats) ||
    !money(v.coins) ||
    typeof v.canAfford !== "boolean"
  )
    return false;
  const n = v.next;
  if (n === null) return v.level === v.maxLevel && !v.canAfford;
  return (
    v.level < v.maxLevel &&
    isObject(n) &&
    n.level === v.level + 1 &&
    money(n.cost) &&
    n.cost !== "0" &&
    stats(n.stats) &&
    typeof n.quote === "string" &&
    /^[0-9a-f]{64}$/.test(n.quote) &&
    v.canAfford === BigInt(v.coins) >= BigInt(n.cost)
  );
}
export class ApiFailure extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
  ) {
    super(code);
  }
}
export type Attempt = { owner: string; key: string; quote: string };
export async function fetchUpgrade(
  hero: string,
  owner: string,
  attempt?: Attempt,
): Promise<Quote> {
  if (attempt && attempt.owner !== owner)
    throw new ApiFailure(409, "profile_changed");
  const res = await fetch(
    "/api/v1/profile/heroes/" + encodeURIComponent(hero) + "/upgrade",
    {
      method: attempt ? "POST" : "GET",
      credentials: "same-origin",
      cache: "no-store",
      headers: attempt
        ? {
            "X-Expected-Profile": owner,
            "Idempotency-Key": attempt.key,
            "X-Upgrade-Quote": attempt.quote,
          }
        : { "X-Expected-Profile": owner },
    },
  );
  const data: unknown = await res.json().catch(() => null);
  if (!res.ok)
    throw new ApiFailure(
      res.status,
      isObject(data) &&
        isObject(data.error) &&
        typeof data.error.code === "string"
        ? data.error.code
        : "unknown",
    );
  if (!valid(data, hero)) throw Error("Некорректный ответ сервера");
  return data;
}
