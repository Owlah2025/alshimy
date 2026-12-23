#!/usr/bin/env node
/**
 * `npm run screenshots` — takes the review pictures of every page of the data set (T065), and
 * `npm run screenshots -- / /series /admin` of those paths alone. `ALSHIMY_E2E_SEED=public` chooses the
 * public pages (e2e/visual/pages.ts).
 *
 * Playwright reads extra arguments as test filters, so the paths travel in an environment variable
 * and only the four visual projects run, with the picture spec alone (not the baseline check). Pictures land in `frontend/screenshots/<branch>/`.
 */
import { spawnSync } from "node:child_process";

const paths = process.argv.slice(2).filter((value) => value.startsWith("/"));

const projects = ["visual-390-light", "visual-390-dark", "visual-1440-light", "visual-1440-dark"];
const result = spawnSync(
  "npx",
  ["playwright", "test", "e2e/visual/screenshots.spec.ts", ...projects.flatMap((name) => ["--project", name])],
  { stdio: "inherit", env: { ...process.env, ALSHIMY_SCREENSHOT_PATHS: paths.join(",") } },
);
process.exit(result.status ?? 1);
