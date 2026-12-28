/** Server projections only. The client never recomputes rewards or unlocks. */
export interface CampaignNode {
  id: string;
  chapterId: string;
  name: string;
  archetypeId: string;
  requiresAll: string[];
  map: { x: number; y: number };
  firstClearCoins: number;
  coinsPerHour: number;
  status: "available" | "cleared" | "locked";
  defenders: { slot: number; heroId: string }[];
}
export interface Campaign {
  campaignVersion: string;
  chapters: { id: string; name: string }[];
  archetypes: { id: string; name: string; tell: string }[];
  nodes: CampaignNode[];
  heroes: { heroId: string; level: number }[];
}
export interface Idle {
  asOf: string;
  coins: string;
  coinsPerHour: number;
  elapsedSeconds: number;
  capSeconds: number;
}
export interface Claim {
  asOf: string;
  claimedCoins: string;
}
export interface BattleReceipt {
  nodeId: string;
  firstClear: boolean;
  coinsGranted: number;
  battle: unknown;
}
export type Picks = readonly { slot: number; heroId: string }[];
class ResponseError extends Error {
  constructor(
    public readonly status: number,
    public readonly code: string,
  ) {
    super(code);
  }
}
export function ownerChanged(e: unknown): boolean {
  return (
    e instanceof ResponseError &&
    (e.status === 401 || e.code === "profile_changed")
  );
}
export function message(e: unknown): string {
  if (!(e instanceof ResponseError))
    return "Связь прервалась. Можно безопасно повторить.";
  if (e.code === "profile_changed")
    return "Профиль сменился. Старое действие сохранено для прежнего профиля.";
  if (e.code === "unauthenticated")
    return "Сессия истекла. Сервер не подтвердил профиль.";
  if (e.code === "node_locked") return "Путь закрыт. Обнови карту.";
  if (e.code === "invalid_formation" || e.code === "unavailable_hero")
    return "Проверь состав: нужны пять доступных героев.";
  if (e.code === "idempotency_conflict")
    return "Ключ действия уже использован для другой команды.";
  return e.status === 404 || e.status === 405
    ? "Кампания недоступна на этом сервере. Учебные вылазки доступны в лагере."
    : "Сервер не подтвердил действие. Попробуй ещё раз.";
}
async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch("/api/v1/" + path, {
    ...init,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok) {
    const error = await response.json().catch(() => null);
    throw new ResponseError(response.status, error?.error?.code ?? "");
  }
  return response.json() as Promise<T>;
}
let guest: Promise<string> | undefined;
export function enter(): Promise<string> {
  return (guest ??= request<{ id: string }>("session/guest", { method: "POST" })
    .then((p) => {
      if (!p.id) throw Error("missing profile");
      return p.id;
    })
    .finally(() => {
      guest = undefined;
    }));
}
const expected = (owner: string) => ({ "X-Expected-Profile": owner });
export const readMap = (owner: string) =>
  request<Campaign>("campaign", { headers: expected(owner) });
export const readWallet = (owner: string) =>
  request<{ coins: string }>("profile/wallet", { headers: expected(owner) });
export const readChest = (owner: string) =>
  request<Idle>("profile/idle", { headers: expected(owner) });
type Intent =
  | { kind: "claim"; key: string }
  | { kind: "battle"; key: string; nodeId: string; formation: Picks };
export type Pending = Intent & { owner: string };
type Journal = { pending?: Pending; receipts: { id: string; text: string }[] };
/** Session-scoped retry envelope; retains only server receipts, never account state or credentials. */
export function journal(owner: string) {
  const key = "ember:orders:v1:" + owner;
  let state: Journal = { receipts: [] };
  try {
    const v = sessionStorage.getItem(key);
    if (v) {
      state = JSON.parse(v);
      // v1 envelopes had no owner field but were stored under the authenticated owner key.
      if (state.pending)
        state.pending = {
          ...state.pending,
          owner: state.pending.owner ?? owner,
        };
      if (state.pending?.owner !== undefined && state.pending.owner !== owner)
        delete state.pending;
    }
  } catch {
    /* Storage may be disabled. */
  }
  const save = () => {
    try {
      sessionStorage.setItem(key, JSON.stringify(state));
    } catch {
      /* In-memory until the tab closes. */
    }
  };
  return {
    owner,
    get pending() {
      return state.pending;
    },
    get receipts() {
      return state.receipts;
    },
    start(p: Intent) {
      if (state.pending) return state.pending;
      state.pending = { ...p, owner };
      save();
      return state.pending;
    },
    complete(p: Pending, text: string) {
      if (state.pending?.key !== p.key) return;
      delete state.pending;
      state.receipts = [
        { id: p.key, text },
        ...state.receipts.filter((r) => r.id !== p.key),
      ].slice(0, 8);
      save();
    },
    reject(p: Pending, e: unknown) {
      if (
        e instanceof ResponseError &&
        e.status >= 400 &&
        e.status < 500 &&
        !ownerChanged(e) &&
        e.status !== 408 &&
        e.status !== 429 &&
        state.pending?.key === p.key
      ) {
        delete state.pending;
        save();
      }
    },
  };
}
export function claim(p: Pending) {
  return request<Claim>("profile/idle/claim", {
    method: "POST",
    headers: { ...expected(p.owner), "Idempotency-Key": p.key },
  });
}
export function fight(p: Extract<Pending, { kind: "battle" }>) {
  return request<BattleReceipt>("campaign/battles", {
    method: "POST",
    headers: {
      ...expected(p.owner),
      "Idempotency-Key": p.key,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ nodeId: p.nodeId, formation: p.formation }),
  });
}
const books = new Map<string, ReturnType<typeof journal>>();
export async function activeBook() {
  return bookForOwner(await enter());
}
/** Only pass the owner resolved by the authenticated session endpoint. */
export function bookForOwner(owner: string) {
  const sc = books.get(owner) ?? journal(owner);
  books.set(owner, sc);
  return sc;
}
export async function submitBattle(
  book: ReturnType<typeof journal>,
  order: Extract<Pending, { kind: "battle" }>,
  name: string,
) {
  try {
    const receipt = await fight(order);
    book.complete(order, name + ": +" + receipt.coinsGranted + " мон.");
    return receipt;
  } catch (error) {
    book.reject(order, error);
    throw error;
  }
}
