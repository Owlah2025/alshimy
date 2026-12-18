import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Browser, type BrowserContext, type Locator, type Page } from "@playwright/test";
import { installIssuedSession, issueRotatingSession } from "./rotating-students";

/**
 * D-119 item 13 — one sidebar for every role.
 *
 * Proven against the running product for an Admin, an Instructor and a Student: an icon-first rail
 * that widens over the page on hover and on keyboard focus without moving it, a pin that gives it
 * its own column and survives a reload, a phone drawer behind a named menu button that closes on
 * Esc and hands focus back, the current page marked by more than colour, a mirrored Arabic shell,
 * no horizontal scroll, and no axe violations in the sidebar collapsed, widened or as a drawer.
 */

const ADMIN = { email: "admin@example.test", accountID: "a0000000-0000-0000-0000-000000000000" };
const INSTRUCTOR = { email: "instructor@example.test", accountID: "a0000000-0000-0000-0000-000000000003" };
const STUDENT = { email: "student-active@example.test", accountID: "a0000000-0000-0000-0000-000000000001" };

const ROLES = [
  { name: "Admin", account: ADMIN, testID: "workspace-sidebar", path: "/admin/users", current: "adminUsers" },
  { name: "Instructor", account: INSTRUCTOR, testID: "workspace-sidebar", path: "/instructor/courses", current: "courseBuilder" },
  { name: "Student", account: STUDENT, testID: "learning-sidebar", path: "/learn/dashboard", current: "myCourses" },
] as const;

const RAIL = 68;
const OPEN = 248;
const EVIDENCE = process.env.GRADEX_SIDEBAR_EVIDENCE_DIR;

async function signedIn(browser: Browser, account: { email: string; accountID: string }, viewport: { width: number; height: number }): Promise<{ context: BrowserContext; page: Page }> {
  const context = await browser.newContext({ viewport });
  await installIssuedSession(context, issueRotatingSession(account));
  // The Next.js development indicator is a floating button in the bottom corner of the dev server's
  // pages, exactly where the sidebar's last row is. It does not exist in a production build, so it
  // is taken out of the way here rather than letting it intercept clicks meant for the product.
  await context.addInitScript(() => {
    document.addEventListener("DOMContentLoaded", () => {
      const style = document.createElement("style");
      style.textContent = "nextjs-portal { display: none !important; }";
      document.head.appendChild(style);
    });
  });
  const page = await context.newPage();
  return { context, page };
}

async function width(locator: Locator): Promise<number> {
  const box = await locator.boundingBox();
  expect(box, "the element has no box").not.toBeNull();
  return Math.round(box!.width);
}

/** Where the page's content column starts, measured on the reading edge. */
async function contentEdge(page: Page, dir: "ltr" | "rtl"): Promise<number> {
  return page.evaluate((direction) => {
    const column = document.querySelector('[data-sidebar-pinned] > div.flex-1') as HTMLElement | null;
    if (!column) return -1;
    const rect = column.getBoundingClientRect();
    return Math.round(direction === "rtl" ? window.innerWidth - rect.right : rect.left);
  }, dir);
}

async function expectSettledWidth(locator: Locator, expected: number): Promise<void> {
  await expect.poll(() => width(locator), { message: `sidebar width should settle at ${expected}` }).toBe(expected);
}

async function shot(page: Page, name: string): Promise<void> {
  if (EVIDENCE) await page.screenshot({ path: `${EVIDENCE}/${name}.png` });
}

async function expectNoAxeViolations(page: Page, selector: string, what: string): Promise<void> {
  const results = await new AxeBuilder({ page }).include(selector).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
  expect(results.violations.map((violation) => `${violation.id}: ${violation.nodes.map((node) => node.target.join(" ")).join(", ")}`), what).toEqual([]);
}

test.describe("D-119 item 13: the unified sidebar", () => {
  test.describe.configure({ timeout: 180_000 });

  for (const role of ROLES) {
    test(`${role.name}: the rail widens over the page on hover and focus, and the pin keeps it open`, async ({ browser }) => {
      const { context, page } = await signedIn(browser, role.account, { width: 1440, height: 900 });
      await page.goto(`/en${role.path}`);
      const sidebar = page.getByTestId(role.testID);
      const panel = page.getByTestId(`${role.testID}-panel`);
      await expect(sidebar).toBeVisible();
      // The pointer starts at the top-left corner, which in English is on the rail itself.
      await page.mouse.move(1200, 600);
      await expectSettledWidth(panel, RAIL);
      const restingEdge = await contentEdge(page, "ltr");
      expect(restingEdge).toBe(RAIL);

      // The current page is marked, by aria-current and not only by colour.
      const current = sidebar.getByTestId(`sidebar-link-${role.current}`);
      await expect(current).toHaveAttribute("aria-current", "page");
      await expect(sidebar.locator('[aria-current="page"]')).toHaveCount(1);
      // A list longer than the screen scrolls inside the sidebar, with the current page in view.
      await expect(current).toBeInViewport();
      expect(await current.evaluate((node) => getComputedStyle(node).fontWeight)).toBe("700");
      // Collapsed, every entry still has its name.
      for (const link of await sidebar.getByRole("link").all()) {
        expect((await link.getAttribute("aria-label")) ?? (await link.innerText()).trim(), "a rail entry lost its name").not.toBe("");
      }
      await expectNoAxeViolations(page, `[data-testid="${role.testID}"]`, "collapsed rail");
      await shot(page, `${role.name.toLowerCase()}-en-rail`);

      // Hover: the panel widens over the page; the page does not move.
      await panel.hover();
      await expectSettledWidth(panel, OPEN);
      expect(await contentEdge(page, "ltr")).toBe(restingEdge);
      await expect(current.locator("span")).toHaveCSS("opacity", "1");
      await expectNoAxeViolations(page, `[data-testid="${role.testID}"]`, "widened rail");
      await shot(page, `${role.name.toLowerCase()}-en-hover`);
      await page.mouse.move(1200, 600);
      await expectSettledWidth(panel, RAIL);

      // Keyboard focus inside it widens it too: tab in from the top of the page.
      const insideSidebar = () =>
        page.evaluate((id) => Boolean(document.activeElement?.closest(`[data-testid="${id}"]`)), role.testID);
      for (let presses = 0; presses < 6 && !(await insideSidebar()); presses++) await page.keyboard.press("Tab");
      expect(await insideSidebar(), "Tab never reached the sidebar").toBe(true);
      await expectSettledWidth(panel, OPEN);
      await page.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
      await expectSettledWidth(panel, RAIL);

      // A mouse click on one of its rows leaves the rail free to close once the pointer leaves.
      await panel.hover();
      await sidebar.getByTestId("sidebar-theme").click();
      await page.mouse.move(1200, 600);
      await expectSettledWidth(panel, RAIL);
      await panel.hover();
      await sidebar.getByTestId("sidebar-theme").click();
      await page.mouse.move(1200, 600);

      // Pinned, it takes its own column and the page moves over for it; the choice survives a reload.
      const pin = sidebar.getByTestId("sidebar-pin");
      await expect(pin).toHaveAttribute("aria-pressed", "false");
      await pin.click();
      await expect(pin).toHaveAttribute("aria-pressed", "true");
      await expect(pin).toHaveAccessibleName("Unpin sidebar");
      await page.mouse.move(1200, 600);
      await expectSettledWidth(panel, OPEN);
      await expect.poll(() => contentEdge(page, "ltr")).toBe(OPEN);
      await page.reload();
      await expect(page.getByTestId("sidebar-pin")).toHaveAttribute("aria-pressed", "true");
      await expectSettledWidth(page.getByTestId(`${role.testID}-panel`), OPEN);
      await shot(page, `${role.name.toLowerCase()}-en-pinned`);
      await page.getByTestId("sidebar-pin").click();
      await page.mouse.move(1200, 600);
      await expectSettledWidth(page.getByTestId(`${role.testID}-panel`), RAIL);
      await context.close();
    });

    test(`${role.name}: Arabic mirrors the shell and a phone gets a drawer`, async ({ browser }) => {
      const { context, page } = await signedIn(browser, role.account, { width: 1440, height: 900 });
      await page.goto(`/ar${role.path}`);
      const panel = page.getByTestId(`${role.testID}-panel`);
      await expectSettledWidth(panel, RAIL);
      const box = (await panel.boundingBox())!;
      // The rail sits on the reading edge, which in Arabic is the right.
      expect(Math.round(box.x + box.width)).toBe(1440);
      expect(await contentEdge(page, "rtl")).toBe(RAIL);
      await expect(page.getByTestId(role.testID).getByTestId(`sidebar-link-${role.current}`)).toHaveAttribute("aria-current", "page");
      await expectNoAxeViolations(page, `[data-testid="${role.testID}"]`, "Arabic rail");
      await shot(page, `${role.name.toLowerCase()}-ar-rail`);

      for (const viewport of [{ width: 834, height: 1112 }, { width: 390, height: 844 }]) {
        await page.setViewportSize(viewport);
        for (const locale of ["ar", "en"] as const) {
          await page.goto(`/${locale}${role.path}`);
          await expect(page.locator("main")).toHaveCount(1);
          const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
          expect(overflow, `${locale} at ${viewport.width}px scrolls sideways`).toBeLessThanOrEqual(0);
        }
      }

      // At 390px there is no rail: a named menu button opens the same entries as a drawer.
      await page.goto(`/ar${role.path}`);
      await expect(page.getByTestId(role.testID)).toBeHidden();
      const menu = page.getByTestId("sidebar-menu-button");
      await expect(menu).toHaveAccessibleName("افتح القائمة");
      // The phone bar is the page's banner landmark.
      await expect(page.getByRole("banner").getByTestId("sidebar-menu-button")).toHaveCount(1);
      await menu.click();
      const drawer = page.getByTestId(`${role.testID}-drawer`);
      await expect(drawer).toBeVisible();
      await expect(drawer.getByTestId(`sidebar-link-${role.current}`)).toHaveAttribute("aria-current", "page");
      await expect(drawer.getByTestId("sidebar-pin")).toHaveCount(0);
      await expectNoAxeViolations(page, `[data-testid="${role.testID}-drawer"]`, "phone drawer");
      await shot(page, `${role.name.toLowerCase()}-ar-drawer`);
      await page.keyboard.press("Escape");
      await expect(drawer).toBeHidden();
      await expect(menu).toBeFocused();

      // Choosing an entry closes the drawer and goes there.
      await menu.click();
      const target = page.getByTestId(`${role.testID}-drawer`).getByRole("link").nth(1);
      const href = await target.getAttribute("href");
      await target.click();
      await expect(page.getByTestId(`${role.testID}-drawer`)).toBeHidden();
      if (href && href !== "/") await expect(page).toHaveURL(new RegExp(`${href.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}$`));
      await context.close();
    });
  }

  test("a pinned sidebar is drawn pinned on the first frame, without a jump", async ({ browser }) => {
    const { context, page } = await signedIn(browser, ADMIN, { width: 1440, height: 900 });
    await context.addInitScript(() => {
      window.localStorage.setItem("gradex.sidebar.pinned", "1");
      // The panel's width on the first frame it is painted, recorded inside the page.
      const record = () => {
        const panel = document.querySelector('[data-testid="workspace-sidebar-panel"]');
        if (!panel) return false;
        requestAnimationFrame(() => {
          (window as unknown as { __firstWidth?: number }).__firstWidth = Math.round(panel.getBoundingClientRect().width);
        });
        return true;
      };
      const observer = new MutationObserver(() => {
        if (record()) observer.disconnect();
      });
      observer.observe(document, { childList: true, subtree: true });
    });
    await page.goto("/en/admin/users");
    await expect.poll(() => page.evaluate(() => (window as unknown as { __firstWidth?: number }).__firstWidth)).toBe(OPEN);
    await expect(page.locator("html")).toHaveAttribute("data-sidebar-pinned", "true");
    await expect(page.getByTestId("sidebar-pin")).toHaveAttribute("aria-pressed", "true");
    expect(await contentEdge(page, "ltr")).toBe(OPEN);
    await context.close();
  });

  test("a touch tablet gets the sidebar open as its own column, with no hover to wait for", async ({ browser }) => {
    const context = await browser.newContext({ viewport: { width: 834, height: 1112 }, hasTouch: true });
    await installIssuedSession(context, issueRotatingSession(INSTRUCTOR));
    const page = await context.newPage();
    for (const locale of ["en", "ar"] as const) {
      await page.goto(`/${locale}/instructor/courses`);
      expect(await page.evaluate(() => window.matchMedia("(pointer: coarse)").matches), "the tablet reports a touch pointer").toBe(true);
      const panel = page.getByTestId("workspace-sidebar-panel");
      await expectSettledWidth(panel, OPEN);
      expect(await contentEdge(page, locale === "ar" ? "rtl" : "ltr")).toBe(OPEN);
      await expect(page.getByTestId("sidebar-link-courseBuilder").locator("span")).toHaveCSS("opacity", "1");
      // Nothing to pin where the sidebar is always open.
      await expect(page.getByTestId("sidebar-pin")).toBeHidden();
      const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(overflow, `${locale} touch tablet scrolls sideways`).toBeLessThanOrEqual(0);
      await expectNoAxeViolations(page, '[data-testid="workspace-sidebar"]', "touch tablet sidebar");
      await shot(page, `instructor-${locale}-touch-tablet`);
    }
    await context.close();
  });
});
