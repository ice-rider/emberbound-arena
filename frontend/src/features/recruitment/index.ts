export type Intent = { poolVersion: string } & (
  { mode: "draw" } | { mode: "choose"; heroId: string }
);
export interface Offer {
  poolVersion: string;
  tickets: number;
  misses: number;
  entries: { heroId: string; bp: number; owned: boolean; copies: number }[];
  choiceRequired: boolean;
  drawCost: number;
  choiceCost: number;
  selectable: string[];
  newBp: number;
  quote: string;
}
export interface Receipt {
  poolVersion: string;
  mode: "draw" | "choose";
  ticketsSpent: number;
  tickets: number;
  heroId: string;
  outcome: "new" | "duplicate";
  grant: { kind: "hero_level_1" | "hero_copy"; units: number };
  missesBefore: number;
  missesAfter: number;
}
export interface Order {
  owner: string;
  quote: string;
  key: string;
  intent: Intent;
}
const url = "/api/v1/profile/recruitment";
const rec = (v: unknown): v is Record<string, unknown> =>
  !!v && typeof v === "object";
const nat = (v: unknown): v is number =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
const hex = (v: unknown): v is string =>
  typeof v === "string" && /^[0-9a-f]{64}$/.test(v);
const id = (v: unknown): v is string =>
  typeof v === "string" && /^[a-z][a-z0-9-]{0,62}$/.test(v);
const intent = (v: unknown): v is Intent =>
  rec(v) &&
  v.poolVersion === "shoal.v1" &&
  ((v.mode === "draw" && v.heroId === undefined) ||
    (v.mode === "choose" && id(v.heroId)));
export function validOffer(v: unknown): v is Offer {
  if (
    !rec(v) ||
    v.poolVersion !== "shoal.v1" ||
    !hex(v.quote) ||
    !nat(v.tickets) ||
    v.tickets > 12 ||
    !nat(v.misses) ||
    v.misses > 2 ||
    typeof v.choiceRequired !== "boolean" ||
    v.drawCost !== 1 ||
    v.choiceCost !== (v.choiceRequired ? 1 : 3) ||
    !Array.isArray(v.entries) ||
    v.entries.length !== 3 ||
    !Array.isArray(v.selectable) ||
    !v.selectable.every(id)
  )
    return false;
  const entries = v.entries;
  if (
    !entries.every(
      (e) =>
        rec(e) &&
        id(e.heroId) &&
        nat(e.bp) &&
        e.bp > 0 &&
        typeof e.owned === "boolean" &&
        nat(e.copies),
    )
  )
    return false;
  const open = entries.filter((e) => !e.owned),
    ids = new Set(entries.map((e) => e.heroId)),
    choices = new Set(v.selectable);
  return (
    ids.size === entries.length &&
    entries.reduce((s, e) => s + e.bp, 0) === 10000 &&
    v.newBp === open.reduce((s, e) => s + e.bp, 0) &&
    choices.size === open.length &&
    choices.size === v.selectable.length &&
    open.every((e) => choices.has(e.heroId)) &&
    v.choiceRequired === (open.length > 0 && v.misses === 2)
  );
}
function receipt(v: unknown, i: Intent): v is Receipt {
  return (
    rec(v) &&
    v.poolVersion === i.poolVersion &&
    v.mode === i.mode &&
    id(v.heroId) &&
    (i.mode === "draw" || i.heroId === v.heroId) &&
    nat(v.tickets) &&
    v.tickets <= 12 &&
    (v.ticketsSpent === 1 || v.ticketsSpent === 3) &&
    nat(v.missesBefore) &&
    nat(v.missesAfter) &&
    v.missesBefore <= 2 &&
    v.missesAfter <= 2 &&
    rec(v.grant) &&
    v.grant.units === 1 &&
    ((v.outcome === "new" && v.grant.kind === "hero_level_1") ||
      (v.outcome === "duplicate" && v.grant.kind === "hero_copy"))
  );
}
export class RecruitFailure extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
  ) {
    super(code);
  }
}
async function request(init: RequestInit) {
  const res = await fetch(url, {
    credentials: "same-origin",
    cache: "no-store",
    ...init,
  });
  const data: unknown = await res.json().catch(() => null);
  if (!res.ok)
    throw new RecruitFailure(
      res.status,
      rec(data) && rec(data.error) && typeof data.error.code === "string"
        ? data.error.code
        : "unknown",
    );
  return data;
}
export async function preview(owner: string) {
  const v = await request({ headers: { "X-Expected-Profile": owner } });
  if (!validOffer(v)) throw Error("Некорректное предложение");
  return v;
}
export async function redeem(p: Order) {
  const v = await request({
    method: "POST",
    headers: {
      "X-Expected-Profile": p.owner,
      "X-Recruitment-Quote": p.quote,
      "Idempotency-Key": p.key,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(p.intent),
  });
  if (!receipt(v, p.intent)) throw Error("Некорректная квитанция");
  return v;
}
const same = (a: Order, b: Order) =>
  a.owner === b.owner &&
  a.key === b.key &&
  a.quote === b.quote &&
  a.intent.poolVersion === b.intent.poolVersion &&
  a.intent.mode === b.intent.mode &&
  (a.intent.mode === "draw" ||
    (b.intent.mode === "choose" && a.intent.heroId === b.intent.heroId));
export function journal(owner: string, storage: Storage = sessionStorage) {
  const slot = "ember:shoal:v1:" + owner;
  function read(): Order | null {
    const raw = storage.getItem(slot);
    if (raw === null) return null;
    const p: unknown = JSON.parse(raw);
    if (
      !rec(p) ||
      p.owner !== owner ||
      !hex(p.quote) ||
      typeof p.key !== "string" ||
      !p.key ||
      !intent(p.intent)
    )
      throw Error("Повреждена запись подтверждения");
    return p as unknown as Order;
  }
  function begin(quote: string, i: Intent) {
    if (read()) throw Error("Есть неподтверждённое действие");
    const p: Order = { owner, key: crypto.randomUUID(), quote, intent: i };
    storage.setItem(slot, JSON.stringify(p));
    return p;
  }
  function clear(p: Order) {
    const current = read();
    if (!current || !same(current, p)) return false;
    storage.removeItem(slot);
    return true;
  }
  function matches(p: Order) {
    const current = read();
    return !!current && same(current, p);
  }
  return { read, begin, clear, matches };
}
export function definitive(e: unknown) {
  return (
    e instanceof RecruitFailure &&
    e.status >= 400 &&
    e.status < 500 &&
    ![401, 403, 408, 429].includes(e.status) &&
    e.code !== "profile_changed"
  );
}
export function explain(e: unknown) {
  if (e instanceof RecruitFailure) {
    const messages: Record<string, string> = {
      profile_changed:
        "Профиль сменился. Старое действие сохранено для прежнего профиля.",
      unauthenticated: "Сессия истекла. Обнови профиль.",
      stale_quote: "Условия изменились. Проверь новое предложение.",
      insufficient_earned:
        "Недостаточно билетов. Первый проход нового узла даёт один билет.",
      choice_required: "Гарантирован выбор нового героя.",
      not_selectable: "Этот герой уже недоступен для выбора.",
      pool_changed: "Набор обновился.",
    };
    if (messages[e.code]) return messages[e.code]!;
  }
  return "Подтверждения сервера нет. Повтори действие с тем же номером.";
}
