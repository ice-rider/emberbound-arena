export interface Hero {
  readonly heroId: string;
  readonly name: string;
  readonly title: string;
  readonly school: string;
  readonly role: string;
  readonly baseStats: {
    readonly hp: number;
    readonly attack: number;
    readonly defense: number;
  };
  readonly signature: { readonly id: string; readonly display: string };
}
export interface Roster {
  heroes: readonly Hero[];
  encounters: readonly {
    encounterId: string;
    name: string;
    defenders: readonly { slot: number; heroId: string }[];
    baseline: readonly { slot: number; heroId: string }[];
  }[];
}
export const schools: Readonly<Record<string, string>> = {
  kiln: "Горн",
  tide: "Прилив",
  fold: "Складка",
};
export const roles: Readonly<Record<string, string>> = {
  "row-warden": "Дозорный",
  "rear-mender": "Швея межи",
  "line-breaker": "Волнолом",
  anchor: "Защитник",
  mender: "Лекарь",
  raider: "Налётчик",
  sweeper: "Залповик",
  "row-mender": "Целитель ряда",
  bulwark: "Страж",
  piercer: "Стрелок",
  disruptor: "Прерыватель",
  finisher: "Добиватель",
  battery: "Проводник",
};
export const groups: Readonly<Record<string, string>> = {
  "row-warden": "Передняя линия",
  "rear-mender": "Поддержка",
  "line-breaker": "Урон",
  anchor: "Передняя линия",
  bulwark: "Передняя линия",
  mender: "Поддержка",
  "row-mender": "Поддержка",
  battery: "Поддержка",
  disruptor: "Контроль",
  raider: "Урон",
  piercer: "Урон",
  finisher: "Урон",
  sweeper: "Урон",
};
export async function fetchRoster(): Promise<Roster> {
  const response = await fetch("./content/roster.json");
  if (!response.ok) throw Error("Не удалось загрузить каталог героев");
  return response.json() as Promise<Roster>;
}
