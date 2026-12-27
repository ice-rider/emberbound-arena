export interface Scout {
  readonly name: string;
  readonly role: string;
}
export const startingParty = [
  { name: "Эйра", role: "Следопыт" },
  { name: "Ольв", role: "Хранитель" },
  { name: "Мирра", role: "Сказитель" },
] as const satisfies readonly Scout[];
