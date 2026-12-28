export const routes = [
  "camp",
  "battle",
  "formation",
  "campaign",
  "collection",
  "equipment",
] as const;
export type Route = (typeof routes)[number];
export function readRoute(hash: string): Route {
  return (
    routes.find(
      (route) =>
        (["collection", "equipment"].includes(route)
          ? hash.split("?")[0]
          : hash) ===
        "#" + route,
    ) ?? "camp"
  );
}
