#!/usr/bin/env node
/**
 * `npm run screenshots` — takes the review pictures of every page of the data set (T065), and
 * `npm run screenshots -- / /series /admin` of those paths alone. `npm run screenshots -- 390` takes those
 * of one width. `ALSHIMY_E2E_SEED=public` chooses the public pages (e2e/visual/pages.ts).
 *
 * Playwright reads extra arguments as test filters, so the paths travel in an environment variable
 * and only the four visual projects run, with the picture spec alone (not the baseline check). Pictures land in `frontend/screenshots/<branch>/`.
 */
import { spawnSync } from "node:child_process";

const wanted = process.argv.slice(2);
const paths = wanted.filter((value) => value.startsWith("/"));

const WIDTHS = ["390", "1440"];
const widths = wanted.filter((value) => !value.startsWith("/"));
const unknown = widths.filter((width) => !WIDTHS.includes(width));
if (unknown.length > 0) {
  console.error(`No pictures are taken at the width ${unknown.join(", ")}. There are ${WIDTHS.join(" and ")}.`);
  process.exit(1);
}
const projects = (widths.length > 0 ? widths : WIDTHS).flatMap((width) => [`visual-${width}-light`, `visual-${width}-dark`]);
const result = spawnSync(
  "npx",
  ["playwright", "test", "e2e/visual/screenshots.spec.ts", ...projects.flatMap((name) => ["--project", name])],
  { stdio: "inherit", env: { ...process.env, ALSHIMY_SCREENSHOT_PATHS: paths.join(",") } },
);
process.exit(result.status ?? 1);
