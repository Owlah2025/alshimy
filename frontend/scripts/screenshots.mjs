#!/usr/bin/env node
/**
 * `npm run screenshots -- / /series /admin` — takes the review pictures (T065).
 *
 * Playwright reads extra arguments as test filters, so the paths travel in an environment variable
 * and only the four visual projects run, with the picture spec alone (not the baseline check). Pictures land in `frontend/screenshots/<branch>/`.
 */
import { spawnSync } from "node:child_process";

const paths = process.argv.slice(2).filter((value) => value.startsWith("/"));
if (paths.length === 0) {
  console.error("usage: npm run screenshots -- <path> [path…]   e.g. npm run screenshots -- / /series /admin");
  process.exit(2);
}

const projects = ["visual-390-light", "visual-390-dark", "visual-1440-light", "visual-1440-dark"];
const result = spawnSync(
  "npx",
  ["playwright", "test", "e2e/visual/screenshots.spec.ts", ...projects.flatMap((name) => ["--project", name])],
  { stdio: "inherit", env: { ...process.env, ALSHIMY_SCREENSHOT_PATHS: paths.join(",") } },
);
process.exit(result.status ?? 1);
