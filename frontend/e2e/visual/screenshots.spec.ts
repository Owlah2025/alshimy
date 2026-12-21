import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { test } from "@playwright/test";
import { ADMIN_PAGE_PACE_MS } from "../session/sign-in";
import { openForPicture, opensMenu, pictureName } from "./open-page";

/**
 * T065 — pictures of the pages for the review (constitution II, SC-006).
 *
 * `npm run screenshots -- / /series /admin` writes
 * `frontend/screenshots/<branch>/<page>-<width>-<theme>.png` for each path in each of the four
 * visual projects (390×844 and 1440×900, light and dark). The folder is git-ignored. Admin paths
 * are taken signed in as the seeded admin. `/#menu` is the home page with the menu open, at 390 px.
 *
 * `ALSHIMY_SCREENSHOT_FULL=1` takes the whole length of each page instead of its first screen.
 *
 * The pictures are made to be byte-identical from run to run: the clock is fixed, motion is reduced,
 * animations and the caret are off, and the shot waits for the fonts. CI takes them twice and
 * compares the hashes (T066).
 */

function requestedPaths(): string[] {
  const raw = process.env.ALSHIMY_SCREENSHOT_PATHS ?? "/";
  return raw.split(",").map((value) => value.trim()).filter(Boolean);
}

function branchName(): string {
  const fromCI = process.env.GITHUB_HEAD_REF || process.env.GITHUB_REF_NAME;
  if (fromCI) return fromCI;
  try {
    return execFileSync("git", ["rev-parse", "--abbrev-ref", "HEAD"], { encoding: "utf-8" }).trim();
  } catch {
    return "local";
  }
}

function outputDirectory(): string {
  const root = process.env.ALSHIMY_SCREENSHOT_DIR || path.join(__dirname, "..", "..", "screenshots");
  return path.join(root, branchName().replace(/[^a-zA-Z0-9._-]+/g, "-"));
}

for (const route of requestedPaths()) {
  test(`picture of ${route}`, async ({ context }, testInfo) => {
    test.skip(opensMenu(route) && testInfo.project.use.viewport!.width >= 1024, "the menu opens below 1024 px only");
    if (route.startsWith("/admin")) await new Promise((resolve) => setTimeout(resolve, ADMIN_PAGE_PACE_MS));
    const page = await openForPicture(context, route);
    const directory = outputDirectory();
    fs.mkdirSync(directory, { recursive: true });
    const file = path.join(directory, pictureName(route, testInfo));
    // Like toHaveScreenshot, keep shooting until two shots in a row are the same, so a picture never
    // catches the page between two states (the open menu once differed between runs without this).
    const shoot = () => page.screenshot({ fullPage: process.env.ALSHIMY_SCREENSHOT_FULL === "1", animations: "disabled", caret: "hide", scale: "css" });
    let previous = await shoot();
    for (let attempt = 0; attempt < 10; attempt += 1) {
      await page.waitForTimeout(100);
      const current = await shoot();
      if (current.equals(previous)) break;
      previous = current;
    }
    fs.writeFileSync(file, previous);
  });
}
