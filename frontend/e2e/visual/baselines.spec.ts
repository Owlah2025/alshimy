import { expect, test } from "@playwright/test";
import { SEEDED_ITEM_ID, SEEDED_SERIES_ID } from "../session/principals";
import { openForPicture, opensMenu, pictureName } from "./open-page";

/**
 * The accepted screens as committed visual baselines (constitution II; 001 T072, 002 T060).
 *
 * Ahmed accepted the layouts of feature 001 on 2026-12-19 and the content admin of feature 002, on a
 * desktop and on a phone, on 2026-12-21. Each page is compared, in each of
 * the four visual projects (390×844 and 1440×900, light and dark), with its committed picture in
 * `e2e/visual/baselines/<page>-<width>-<theme>.png`; any changed pixel fails the check.
 *
 * The baselines are the CI Screenshots job's pictures of a production build, so the check runs in
 * that job only: another machine draws fonts differently. To accept a new layout, take the
 * pictures that CI commits under `specs/<feature>/screenshots/` and copy them over the baselines,
 * in a commit of their own, once Ahmed has accepted them.
 *
 * `/#menu` and `/admin#menu` are those pages with the menu open; the menu button exists below 1024 px
 * only, so they have baselines at 390 px alone.
 *
 * `/styleguide` is not a baseline: it is a development page, and its phone width was left for
 * later.
 */
const ACCEPTED_PAGES = [
  "/",
  "/#menu",
  "/series",
  "/auth/login",
  "/admin",
  "/admin#menu",
  "/admin/series",
  "/admin/series?tab=items",
  "/admin/series?tab=taxonomy",
  "/admin/series?tab=trash",
  "/admin/series/new",
  `/admin/series/${SEEDED_SERIES_ID}?lesson=4`,
  `/admin/series/${SEEDED_SERIES_ID}/bulk-audio#files`,
  `/admin/items/${SEEDED_ITEM_ID}`,
  "/admin/settings",
  "/admin/settings?tab=admins",
  "/admin/settings?tab=channels",
  "/admin/settings?tab=questions",
];

for (const route of ACCEPTED_PAGES) {
  test(`layout of ${route} matches its baseline`, async ({ context }, testInfo) => {
    test.skip(opensMenu(route) && testInfo.project.use.viewport!.width >= 1024, "the menu opens below 1024 px only");
    const page = await openForPicture(context, route);
    await expect(page).toHaveScreenshot(pictureName(route, testInfo), {
      fullPage: false,
      animations: "disabled",
      caret: "hide",
      scale: "css",
    });
  });
}
