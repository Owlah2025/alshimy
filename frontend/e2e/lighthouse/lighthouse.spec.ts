import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { chromium } from "@playwright/test";
import { expect, test } from "../test";
import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import { lessonHref, seriesHref } from "../../src/lib/public-links";
import { signedInAdmin } from "../public/admin-api";
import { KAHF, NAWAWI } from "../public/pages";
import { ADMIN } from "../session/principals";
import { issueSession } from "../session/sign-in";
import { CHANNEL, youTube } from "../youtube";

/**
 * Lighthouse mobile scores for `/`, without and with a live lesson, a series, a lesson with a video and a sound, the form
 * of «اسأل الشيخ», «سؤال وجواب» with one of its answers, the page before an exam, the form of a new account, and the list of
 * series in the panel: below 85 for performance or 95 for accessibility the check fails (spec 002, FR-024; spec 003, SC-006;
 * spec 006, SC-011; spec 007, T065). Run against a production build with the public data:
 *
 *   ALSHIMY_E2E_SEED=public ALSHIMY_E2E_FRONTEND_MODE=production npx playwright test --project lighthouse
 *
 * Lighthouse is fetched by `npx` when this runs; it is not a dependency of the project. The admin page is
 * measured signed in as the seeded admin, with the session cookie sent as a request header. The
 * scores are written to `ALSHIMY_LIGHTHOUSE_DIR` (default `test-results/lighthouse`) and printed
 * before they are judged, so a failing run can still be read.
 */

const LIGHTHOUSE = "lighthouse@12";
const outputDirectory = process.env.ALSHIMY_LIGHTHOUSE_DIR || path.join(__dirname, "..", "..", "test-results", "lighthouse");

const MINIMUM = { performance: 85, accessibility: 95 };

type Scores = { route: string; performance: number; accessibility: number };

/** `name` is the file of the full report; the summary of CI's Lighthouse job reads the same names. */
function audit(name: string, route: string, headers: Record<string, string> | null = null): Scores {
  fs.mkdirSync(outputDirectory, { recursive: true });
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
  // The scores of another page, such as the sign-in page after a redirect, say nothing about this one.
  expect(decodeURI(new URL(result.finalDisplayedUrl).pathname), `the page that was measured for ${name}`).toBe(decodeURI(route));
  return {
    route: decodeURI(route),
    performance: Math.round(result.categories.performance.score * 100),
    accessibility: Math.round(result.categories.accessibility.score * 100),
  };
}

/** Puts a stream of the run's YouTube on the front page for as long as `measure` takes. */
async function whileLive(measure: () => Scores): Promise<Scores> {
  const admin = await signedInAdmin();
  const link = await admin.setYouTube(CHANNEL);
  try {
    await youTube({ do: "start_live", video: "testlive001", title: "درس تجريبي مباشر", viewers: 312 });
    await expect.poll(async () => (await (await fetch(`${frontendOrigin()}/api/v1/live`)).json()).live?.youtube_id, { timeout: 40_000 }).toBe("testlive001");
    return { ...measure(), route: "/ (live)" };
  } finally {
    await youTube({ do: "reset" });
    await admin.setYouTube(link);
    await admin.close();
  }
}

test("Lighthouse mobile scores for the pages of visitors and /admin/series", async () => {
  test.setTimeout(1_200_000);
  const session = issueSession(ADMIN);
  const scores = [
    audit("home", "/"),
    audit("series", seriesHref(NAWAWI.slug)),
    audit("lesson", lessonHref(NAWAWI.slug, 3)),
    audit("ask", "/ask"),
    audit("answers", "/qa"),
    audit("answer", `/qa/${KAHF.address}`),
    audit("exam", `/exams/${encodeURIComponent(NAWAWI.slug)}`),
    audit("signup", "/auth/signup"),
    audit("admin", "/admin/series", { Cookie: `${session.cookie_name}=${session.cookie_value}` }),
    await whileLive(() => audit("home-live", "/")),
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
