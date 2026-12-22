import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { chromium, expect, test } from "@playwright/test";
import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import { ADMIN } from "../session/principals";
import { issueSession } from "../session/sign-in";

/**
 * Lighthouse mobile scores for `/` and `/admin`: below 85 for performance or 95 for accessibility the
 * check fails (spec 002, FR-024). Run against a production build:
 *
 *   ALSHIMY_E2E_FRONTEND_MODE=production npx playwright test --project lighthouse
 *
 * Lighthouse is fetched by `npx` when this runs; it is not a dependency of the project. `/admin` is
 * measured signed in as the seeded admin, with the session cookie sent as a request header. The
 * scores are written to `ALSHIMY_LIGHTHOUSE_DIR` (default `test-results/lighthouse`) and printed
 * before they are judged, so a failing run can still be read.
 */

const LIGHTHOUSE = "lighthouse@12";
const outputDirectory = process.env.ALSHIMY_LIGHTHOUSE_DIR || path.join(__dirname, "..", "..", "test-results", "lighthouse");

const MINIMUM = { performance: 85, accessibility: 95 };

type Scores = { route: string; performance: number; accessibility: number };

function audit(route: string, headers: Record<string, string> | null): Scores {
  fs.mkdirSync(outputDirectory, { recursive: true });
  const name = route === "/" ? "home" : route.replace(/^\//, "").replace(/\//g, "-");
  const report = path.join(outputDirectory, `${name}.json`);
  const args = [
    "--yes",
    LIGHTHOUSE,
    `${frontendOrigin()}${route}`,
    "--quiet",
    "--form-factor=mobile",
    "--only-categories=performance,accessibility",
    "--output=json",
    `--output-path=${report}`,
    "--chrome-flags=--headless=new --no-sandbox",
  ];
  if (headers) args.push(`--extra-headers=${JSON.stringify(headers)}`);
  execFileSync("npx", args, {
    stdio: "inherit",
    env: { ...process.env, CHROME_PATH: chromium.executablePath() },
    timeout: 240_000,
  });
  const result = JSON.parse(fs.readFileSync(report, "utf-8"));
  return {
    route,
    performance: Math.round(result.categories.performance.score * 100),
    accessibility: Math.round(result.categories.accessibility.score * 100),
  };
}

test("Lighthouse mobile scores for / and /admin", async () => {
  test.setTimeout(600_000);
  const session = issueSession(ADMIN);
  const scores = [
    audit("/", null),
    audit("/admin", { Cookie: `${session.cookie_name}=${session.cookie_value}` }),
  ];
  fs.writeFileSync(path.join(outputDirectory, "scores.json"), JSON.stringify(scores, null, 2));
  for (const score of scores) {
    console.log(`lighthouse ${score.route}: performance ${score.performance}, accessibility ${score.accessibility}`);
  }
  for (const score of scores) {
    expect.soft(score.performance, `performance of ${score.route}`).toBeGreaterThanOrEqual(MINIMUM.performance);
    expect.soft(score.accessibility, `accessibility of ${score.route}`).toBeGreaterThanOrEqual(MINIMUM.accessibility);
  }
});

test("a production build answers 404 for /styleguide", async ({ page }) => {
  test.skip(process.env.ALSHIMY_E2E_FRONTEND_MODE !== "production", "needs the production build");
  const response = await page.goto("/styleguide");
  if (response?.status() !== 404) throw new Error(`/styleguide answered ${response?.status()} in production`);
});
