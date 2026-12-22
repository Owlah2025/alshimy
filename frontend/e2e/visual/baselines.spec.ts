import { expect, test } from "@playwright/test";
import { seedSet } from "../seed-set";
import { openForPicture, pictureName } from "./open-page";
import { photographedAt, PICTURES } from "./pages";

/**
 * The accepted screens as committed visual baselines (constitution II; 001 T072, 002 T060).
 *
 * Each accepted page of this run's data set (pages.ts) is compared, in each of the four visual
 * projects (390×844 and 1440×900, light and dark), with its committed picture in
 * `e2e/visual/baselines/<name>-<width>-<theme>.png`; any changed pixel fails the check.
 *
 * The baselines are the CI Screenshots job's pictures of a production build, so the check runs in
 * that job only: another machine draws fonts differently.
 */
for (const picture of PICTURES[seedSet()].filter((page) => page.accepted)) {
  test(`layout of ${picture.route} matches its baseline`, async ({ context }, testInfo) => {
    test.skip(!photographedAt(picture, testInfo.project.use.viewport!.width), "the menu opens below 1024 px only");
    const page = await openForPicture(context, picture.route);
    await expect(page).toHaveScreenshot(pictureName(picture, testInfo), {
      fullPage: false,
      animations: "disabled",
      caret: "hide",
      scale: "css",
    });
  });
}
