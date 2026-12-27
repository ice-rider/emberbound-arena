/** Required static mount point; fail with a useful message if a template drifts. */
export function requireElement<T extends Element>(
  root: ParentNode,
  selector: string,
): T {
  const match = root.querySelector<T>(selector);
  if (!match) throw new Error(`Missing template element: ${selector}`);
  return match;
}
