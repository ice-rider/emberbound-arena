/** Public HTTP boundary. Server resolves the immutable catalog, foes and seed. */
export interface EncounterRequest {
  encounterId: string;
  formation: readonly { slot: number; heroId: string }[];
}
const messages: Readonly<Record<string, string>> = {
  invalid_formation: "Проверь расстановку: нужны пять разных бойцов.",
  unknown_hero: "Состав изменился. Вернись к выбору героев.",
  unknown_encounter: "Этот бой больше недоступен.",
  simulation_busy: "Сервер боёв занят. Попробуй ещё раз через секунду.",
  simulation_unavailable: "Бои временно недоступны.",
};
export async function simulateBattle(
  request: EncounterRequest,
  signal?: AbortSignal,
): Promise<unknown> {
  const response = await fetch("/api/v1/battles/simulate", {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json" },
    body: JSON.stringify({
      encounterId: request.encounterId,
      formation: request.formation.map(({ slot, heroId }) => ({
        slot,
        heroId,
      })),
    }),
    ...(signal ? { signal } : {}),
  });
  if (!response.ok) {
    const failure: unknown = await response.json().catch(() => null);
    const code =
      typeof failure === "object" &&
      failure !== null &&
      "error" in failure &&
      typeof failure.error === "object" &&
      failure.error !== null &&
      "code" in failure.error &&
      typeof failure.error.code === "string"
        ? failure.error.code
        : "";
    throw Error(
      messages[code] ?? "Не удалось начать бой (HTTP " + response.status + ").",
    );
  }
  return response.json();
}

export type Wave2Request = {
  attackers: EncounterRequest["formation"];
  defenders: EncounterRequest["formation"];
};
export async function simulateWave2(
  request: Wave2Request,
  signal: AbortSignal,
): Promise<unknown> {
  const r = await fetch("/api/v1/battles/wave2/simulate", {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json" },
    body: JSON.stringify(request),
    signal,
  });
  if (!r.ok) throw Error("Учебный бой недоступен (HTTP " + r.status + ").");
  return r.json();
}
