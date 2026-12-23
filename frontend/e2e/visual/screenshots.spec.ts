import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import type { TestInfo } from "@playwright/test";
import { expect, test } from "../test";
import { seedSet } from "../seed-set";
import { openForPicture, pictureName } from "./open-page";
import { photographedAt, PICTURES, type Picture } from "./pages";

/**
 * T065 — pictures of the pages for the review (constitution II, SC-006).
 *
 * `npm run screenshots` writes `frontend/screenshots/<branch>/<name>-<width>-<theme>.png` for every
 * page of this run's data set (pages.ts), and `npm run screenshots -- / /series` for those paths
 * alone, in each of the four visual projects (390×844 and 1440×900, light and dark). A page that is
 * longer than its first screen also gets its whole length, in the folder `full`. Admin paths are
 * taken signed in as the seeded admin. The folder is git-ignored.
 *
 * The pictures are made to be byte-identical from run to run: the clock is fixed, motion is reduced,
 * animations and the caret are off, and the shot waits for the fonts. CI takes them twice and
 * compares the hashes (T066).
 */

const listed = PICTURES[seedSet()];

function requested(): Picture[] {
  const paths = (process.env.ALSHIMY_SCREENSHOT_PATHS ?? "").split(",").map((value) => value.trim()).filter(Boolean);
  if (paths.length === 0) return listed;
  return paths.map((route) => {
    const known = listed.find((picture) => picture.route === route);
    const name = route.replace(/[^a-zA-Z0-9]+/g, "-").replace(/^-+|-+$/g, "") || "home";
    return known ?? { route, name, accepted: false };
  });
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

const widthOf = (testInfo: TestInfo) => testInfo.project.use.viewport!.width;

for (const picture of requested()) {
  test(`picture of ${picture.route}`, async ({ context }, testInfo) => {
    test.skip(!photographedAt(picture, widthOf(testInfo)), "the menu opens below 1024 px only");
    const page = await openForPicture(context, picture);
    // Like toHaveScreenshot, keep shooting until two shots in a row are the same, so a picture never
    // catches the page between two states (the open menu once differed between runs without this).
    const shoot = async (fullPage: boolean) => {
      const once = () => page.screenshot({ fullPage, animations: "disabled", caret: "hide", scale: "css" });
      let previous = await once();
      for (let attempt = 0; attempt < 10; attempt += 1) {
        await page.waitForTimeout(100);
        const current = await once();
        if (current.equals(previous)) break;
        previous = current;
      }
      return previous;
    };
    const directory = outputDirectory();
    const file = pictureName(picture, testInfo);
    fs.mkdirSync(path.join(directory, "full"), { recursive: true });
    fs.writeFileSync(path.join(directory, file), await shoot(false));
    if (await page.evaluate(() => document.documentElement.scrollHeight > window.innerHeight)) {
      fs.writeFileSync(path.join(directory, "full", file), await shoot(true));
    }
  });
}

// Last, so CI cannot publish a set with a picture missing.
test("every listed picture was taken", async ({}, testInfo) => {
  const expected = requested().filter((picture) => photographedAt(picture, widthOf(testInfo)));
  const names = expected.map((picture) => pictureName(picture, testInfo));
  expect(new Set(names).size, "two pages of the list have the same picture name").toBe(names.length);
  expect(names.filter((name) => !fs.existsSync(path.join(outputDirectory(), name)))).toEqual([]);
});
