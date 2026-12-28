import fs from "node:fs";
import AxeBuilder from "@axe-core/playwright";
import type { Browser, Page } from "@playwright/test";
import { strings } from "../src/lib/strings";
import { ADMIN, EXAMINED, LISTENER, LOCKED_STUDENT, SHORT_STUDENT, STUDENT, type SeededPrincipal } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { expect, test } from "./test";

/** US3 of 007 — «حسابي» (`contracts/ui-routes.md`, `/me`; FR-009, FR-010, FR-050; D7 to D10). */

const PHONE = { width: 390, height: 844 };
const WCAG = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];
const words = strings.account;
const nameHint = strings.auth.signup.nameHint;

async function openAccount(browser: Browser, who: SeededPrincipal): Promise<Page> {
  const context = await browser.newContext({ viewport: PHONE });
  const page = await signInWithSeededSession(context, who);
  await page.goto("/me");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("حسابي");
  return page;
}

const name = (page: Page) => page.getByTestId("account-name");
const nameField = (page: Page) => page.getByLabel(strings.auth.signup.name);

test("a student finds the name, what they began to hear and their devices, and goes on from here", async ({ browser }) => {
  const page = await openAccount(browser, LISTENER);
  // Of one person: nobody on the way keeps it, and no search engine.
  const headers = (await page.reload())!.headers();
  expect(headers["cache-control"]).toContain("no-store");
  expect(headers["x-robots-tag"]).toBe("noindex, nofollow");
  await expect(name(page)).toHaveText("سارة أحمد محمود");
  await expect(page.getByTestId("account-profile")).toContainText(LISTENER.email);
  await expect(page.locator('meta[name="robots"][content*="noindex"]')).toHaveCount(1);

  const begun = page.getByTestId("begun-series").getByRole("link", { name: /شرح متن أبي شجاع/ });
  await expect(begun).toContainText("1 من 4");
  await expect(page.getByTestId("own-sessions").getByRole("listitem").first()).toContainText("الجهاز ده");
  // What is not built has no place on the page, and no empty one either (FR-010).
  for (const later of ["شهاداتي", "تيليجرام"]) await expect(page.getByRole("heading", { name: later })).toHaveCount(0);

  await begun.click();
  await expect(page).toHaveURL(/\/series\/[^/]+$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("شرح متن أبي شجاع");
  // This device belongs to a student now, so the menu leads to the account.
  await page.getByTestId("bottom-nav").getByRole("link", { name: "الرئيسية" }).click();
  await page.getByTestId("menu-button").click();
  await page.getByTestId("menu-drawer").getByRole("link", { name: "حسابي" }).click();
  await expect(name(page)).toHaveText("سارة أحمد محمود");
  await page.context().close();
});

test("the exams stand with every attempt and how it ended, and lead to it", async ({ browser }) => {
  const page = await openAccount(browser, EXAMINED.graded);
  const exams = page.getByTestId("own-exams");
  await expect(exams).toContainText("شرح متن أبي شجاع");
  await expect(exams).toContainText("أفضل نتيجة 80% · ناجح · 2 من 3 محاولات");
  await expect(exams.getByRole("link", { name: /المحاولة/ })).toHaveText(["المحاولة 140% · لم تنجح", "المحاولة 280% · ناجح"]);
  await exams.getByRole("link", { name: "80% · ناجح" }).click();
  await expect(page.getByTestId("attempt-graded")).toContainText("12 من 15");
  await page.context().close();

  const none = await openAccount(browser, LISTENER);
  await expect(none.getByText(strings.attempt.mine.empty)).toBeVisible();
  await none.getByRole("link", { name: strings.attempt.mine.find }).click();
  await expect(none).toHaveURL(/\/exams$/);
  await none.context().close();
});

test("a student who heard nothing is shown the way to the series", async ({ browser }) => {
  const page = await openAccount(browser, STUDENT);
  await expect(page.getByText(words.listening.empty)).toBeVisible();
  await expect(page.getByTestId("begun-series")).toHaveCount(0);
  // The name of before has two words: it stays, and the page asks for the third.
  await expect(page.getByText(words.complete)).toBeVisible();
  await page.getByRole("link", { name: words.listening.find }).click();
  await expect(page).toHaveURL(/\/series$/);
  await page.context().close();
});

test("the name is corrected here, never to one that is too short", async ({ browser }) => {
  const page = await openAccount(browser, SHORT_STUDENT);
  const edit = page.getByRole("button", { name: words.edit });

  await edit.click();
  await expect(nameField(page)).toBeFocused();
  await nameField(page).fill("منى حسن");
  await page.getByRole("button", { name: words.save }).click();
  await expect(page.getByTestId("account-name-form")).toContainText(strings.auth.signup.noName);
  await expect(nameField(page)).toBeFocused();
  await expect(name(page)).toHaveText("منى سالم");

  // Changing one's mind changes nothing, and the focus is where it was.
  await page.getByRole("button", { name: words.cancel }).click();
  await expect(edit).toBeFocused();
  await expect(name(page)).toHaveText("منى سالم");

  await edit.click();
  await nameField(page).fill("  منى   حسن سالم ");
  await expect(page.getByText(nameHint.fits)).toBeVisible();
  await page.getByRole("button", { name: words.save }).click();
  await expect(page.getByText(words.saved)).toBeVisible();
  await expect(name(page)).toHaveText("منى حسن سالم");
  await expect(page.getByText(words.complete)).toHaveCount(0);
  await page.reload();
  await expect(name(page)).toHaveText("منى حسن سالم");
  await page.context().close();
});

test("a locked name says why, and has no button", async ({ browser }) => {
  const page = await openAccount(browser, LOCKED_STUDENT);
  await expect(page.getByText(words.locked)).toBeVisible();
  await expect(page.getByRole("button", { name: words.edit })).toHaveCount(0);
  await page.context().close();
});

test("a student ends their sessions on every device from one of them", async ({ browser }) => {
  test.setTimeout(60_000);
  const other = await openAccount(browser, LOCKED_STUDENT);
  const page = await openAccount(browser, LOCKED_STUDENT);
  expect(await page.getByTestId("own-sessions").getByRole("listitem").count()).toBeGreaterThanOrEqual(2);

  const question = page.getByRole("dialog");
  await page.getByRole("button", { name: words.devices.endAll }).click();
  await question.getByRole("button", { name: words.cancel }).click();
  await expect(question).toHaveCount(0);
  await other.reload();
  await expect(name(other)).toBeVisible();

  await page.getByRole("button", { name: words.devices.endAll }).click();
  await question.getByRole("button", { name: words.devices.endAll }).click();
  await expect(page).toHaveURL(/\/auth\/login\?reason=signed-out$/);
  // The mark went with the session: the menu leads to the way in again (research R6).
  expect(await page.evaluate(() => localStorage.getItem("alshimy.account.v1"))).toBeNull();
  await other.goto("/me");
  await expect(other).toHaveURL(/\/auth\/login\?returnTo=%2Fme$/);
  await other.context().close();
  await page.context().close();
});

test("whoever is not a student does not see the page", async ({ browser, page }) => {
  await page.goto("/me");
  await expect(page).toHaveURL(/\/auth\/login\?returnTo=%2Fme$/);

  const context = await browser.newContext({ viewport: PHONE });
  const admin = await signInWithSeededSession(context, ADMIN);
  await admin.goto("/me");
  await expect(admin).toHaveURL(/\/admin(\/|$)/);
  await context.close();
});

test("a busy server does not sign anybody out: the page asks again until it can save", async ({ browser }) => {
  const context = await browser.newContext({ viewport: PHONE });
  const page = await signInWithSeededSession(context, LISTENER);
  let refused = 0;
  await page.route("**/api/v1/session", async (route) => {
    if (refused >= 2) return route.continue();
    refused += 1;
    await route.fulfill({
      status: 503,
      contentType: "application/problem+json",
      body: JSON.stringify({ type: "about:blank", title: "Unavailable", status: 503, code: "UNAVAILABLE" }),
    });
  });
  const answered = page.waitForResponse((response) => response.url().endsWith("/api/v1/session") && response.ok());
  await page.goto("/me");
  await answered;
  expect(refused).toBe(2);
  await expect(page).toHaveURL(/\/me$/);
  await expect(name(page)).toHaveText("سارة أحمد محمود");
  await context.close();
});

test("the page passes axe in both themes, with the form of the name open too", async ({ browser }) => {
  const page = await openAccount(browser, STUDENT);
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme, reducedMotion: "reduce" });
    await page.reload();
    for (const state of ["closed", "open"]) {
      if (state === "open") await page.getByRole("button", { name: words.edit }).click();
      const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze();
      expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${colorScheme}, ${state}`).toEqual([]);
    }
  }
  await page.context().close();
});

/** Pictures for looking at while building; the review's own are made once, at the end. */
test("pictures of the account", async ({ browser }) => {
  const folder = process.env.LOOK_AT;
  test.skip(!folder, "only when somebody wants to look");
  fs.mkdirSync(folder!, { recursive: true });
  for (const [label, who] of [["full", LISTENER], ["locked", LOCKED_STUDENT], ["empty", STUDENT]] as const) {
    const page = await openAccount(browser, who);
    for (const width of [390, 1440]) {
      for (const colorScheme of ["light", "dark"] as const) {
        await page.setViewportSize({ width, height: width === 390 ? 844 : 900 });
        await page.emulateMedia({ colorScheme });
        await page.screenshot({ path: `${folder}/me-${label}-${width}-${colorScheme}.png`, fullPage: true });
      }
    }
    await page.context().close();
  }
});
