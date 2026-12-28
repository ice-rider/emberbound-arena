export function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  text?: string,
) {
  const n = document.createElement(tag);
  if (text) n.textContent = text;
  return n;
}
export function button(text: string, fn: () => void, disabled = false) {
  const b = el("button", text);
  b.type = "button";
  b.onclick = fn;
  b.disabled = disabled;
  return b;
}
export function link(text: string, hash: string) {
  const a = el("a", text);
  a.href = hash;
  return a;
}
export const percent = (bp: number) =>
  new Intl.NumberFormat("ru", { maximumFractionDigits: 2 }).format(bp / 100) +
  "%";
export const tickets = (n: number) =>
  n + " " + (n === 1 ? "билет" : n >= 2 && n <= 4 ? "билета" : "билетов");
