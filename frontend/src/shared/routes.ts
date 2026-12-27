export const routes = ["camp", "battle", "formation"] as const;
export type Route = (typeof routes)[number];
export function readRoute(hash: string): Route {
  return routes.find((route) => hash === "#" + route) ?? "camp";
}
