import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { expect, test } from "@playwright/test";
import { ADMIN } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";

/**
 * T065 — pictures of the pages for the review (constitution II, SC-006).
 *
 * `npm run screenshots -- / /series /admin` writes
 * `frontend/screenshots/<branch>/<page>-<width>-<theme>.png` for each path in each of the four
 * visual projects (390×844 and 1440×900, light and dark). The folder is git-ignored. Admin paths
 * are taken signed in as the seeded admin.
 *
 * The pictures are made to be byte-identical from run to run: the clock is fixed, motion is reduced,
 * animations and the caret are off, and the shot waits for the fonts. CI takes them twice and
 * compares the hashes (T066).
 */

const FIXED_CLOCK = new Date("2026-12-18T09:00:00+02:00");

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

/** `/` → `home`, `/admin/settings` → `admin-settings`. */
export function pageName(route: string): string {
  const trimmed = route.replace(/^\/+|\/+$/g, "");
  return trimmed === "" ? "home" : trimmed.replace(/[^a-zA-Z0-9]+/g, "-");
}

function outputDirectory(): string {
  const root = process.env.ALSHIMY_SCREENSHOT_DIR || path.join(__dirname, "..", "..", "screenshots");
  return path.join(root, branchName().replace(/[^a-zA-Z0-9._-]+/g, "-"));
}

for (const route of requestedPaths()) {
  test(`picture of ${route}`, async ({ context }, testInfo) => {
    const viewport = testInfo.project.use.viewport!;
    const theme = testInfo.project.use.colorScheme === "dark" ? "dark" : "light";

    const page = route.startsWith("/admin") ? await signInWithSeededSession(context, ADMIN) : await context.newPage();
    await page.clock.setFixedTime(FIXED_CLOCK);
    // next-themes follows the device unless a choice is stored; store none, so the project's colour
    // scheme decides the theme.
    await page.addInitScript(() => window.localStorage.removeItem("alshimy-theme"));

    const response = await page.goto(route, { waitUntil: "networkidle" });
    expect(response?.status(), route).toBeLessThan(400);
    await page.evaluate(async () => {
      await document.fonts.ready;
    });

    const directory = outputDirectory();
    fs.mkdirSync(directory, { recursive: true });
    const file = path.join(directory, `${pageName(route)}-${viewport.width}-${theme}.png`);
    await page.screenshot({ path: file, fullPage: false, animations: "disabled", caret: "hide", scale: "css" });
  });
}
