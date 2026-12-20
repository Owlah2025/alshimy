import { expect, test } from "@playwright/test";
import { openForPicture, opensMenu, pictureName } from "./open-page";

/**
 * T072 — the accepted layouts as committed visual baselines (constitution II).
 *
 * Ahmed accepted the layouts of feature 001 on 2026-12-19. Each layout page is compared, in each of
 * the four visual projects (390×844 and 1440×900, light and dark), with its committed picture in
 * `e2e/visual/baselines/<page>-<width>-<theme>.png`; any changed pixel fails the check.
 *
 * The baselines are the CI Screenshots job's pictures of a production build, so the check runs in
 * that job only: another machine draws fonts differently. To accept a new layout, take the
 * pictures that CI commits under `specs/<feature>/screenshots/` and copy them over the baselines,
 * in a commit of their own, once Ahmed has accepted them.
 *
 * `/#menu` is the home page with the menu open (Menu artboard), accepted by Ahmed on 2026-12-19; the
 * menu button exists below 1024 px only, so it has baselines at 390 px alone.
 *
 * `/styleguide` is not a baseline: it is a development page, and its phone width was left for
 * later.
 */
const LAYOUT_PAGES = ["/", "/#menu", "/series", "/admin", "/admin/settings", "/auth/login"];

for (const route of LAYOUT_PAGES) {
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
