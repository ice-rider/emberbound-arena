import type { Route } from "./routes.js";
export interface AtlasEntry {
  chapter: string;
  title: string;
  location: string;
  description: string;
  action: string;
  scene: Route;
}
