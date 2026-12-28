import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { ADMIN, STUDENT } from "./session/principals";
import { expect, test, type HumanCheckPlan } from "./test";

/** The check that the visitor is a person, in the three forms (spec 009, US2; D6, D7). */

/** The seeder's own password for its accounts (`backend/cmd/e2e-seed`). */
const PASSWORD = "StudentPassword123!";
const CLOUDFLARE = "https://challenges.cloudflare.com/**";

const failed = "مقدرناش نتأكد إنك مش روبوت. جرّب تاني.";
const unavailable = "خدمة التأكد مش شغالة دلوقتي. جرّب بعد شوية.";
const blocked = "خطوة التأكد مافتحتش. اقفل مانع الإعلانات أو جرّب متصفح تاني.";

const alert = (page: Page) => page.locator("form").getByRole("alert");
const submit = (page: Page) => page.locator('form button[type="submit"]').click();
const checksMade = (page: Page) => page.evaluate(() => window.humanChecks ?? []);
const plan = (page: Page, next: HumanCheckPlan) =>
  page.evaluate((value) => {
    window.humanCheckPlan = value;
  }, next);

/** Every request to one of the forms' addresses, with the check it carried. */
function sentTo(page: Page, path: string): Array<string | undefined> {
  const sent: Array<string | undefined> = [];
  page.on("request", (request) => {
    if (request.method() === "POST" && request.url().endsWith(path)) sent.push(request.headers()["x-human-check"]);
  });
  return sent;
}

/** One account may try to sign in six times a minute, so the tests share the two seeded ones. */
async function openSignIn(page: Page, first: HumanCheckPlan = {}, password = PASSWORD, { email } = STUDENT) {
  await page.addInitScript((value) => {
    window.humanCheckPlan = value;
  }, first);
  await page.goto("/auth/login");
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(password);
}

test("the check passes unseen, and a wrong password then the right one need no reload", async ({ page }) => {
  const sent = sentTo(page, "/sessions");
  await openSignIn(page, {}, "a wrong passphrase 1");
  await expect.poll(() => checksMade(page)).toEqual(["signin"]);
  expect((await page.getByTestId("human-check").boundingBox())?.height).toBe(0);

  await submit(page);
  await expect(alert(page)).toHaveText("الإيميل أو كلمة السر مش صح.");
  // The next check is made by itself, before anybody asks for it.
  await expect.poll(() => checksMade(page)).toEqual(["signin", "signin"]);

  await page.locator("#password").fill(PASSWORD);
  await submit(page);
  await expect(page).not.toHaveURL(/\/auth\/login/);
  expect(sent).toHaveLength(2);
  expect(sent.every(Boolean)).toBe(true);
});

test("a visitor whom Cloudflare refuses is told so, and nothing is sent", async ({ page }) => {
  const sent = sentTo(page, "/sessions");
  await openSignIn(page, { error: "300010" });
  await submit(page);
  await expect(alert(page)).toHaveText(failed);
  expect(sent).toEqual([]);
  // The password was not the problem, so it does not have to be typed again.
  await expect(page.locator("#password")).toHaveValue(PASSWORD);

  await plan(page, {});
  await submit(page);
  await expect(page).not.toHaveURL(/\/auth\/login/);
});

test("a check that the server does not take is made again at the next try", async ({ page }) => {
  await openSignIn(page, { token: "a-used-token" });
  await submit(page);
  await expect(alert(page)).toHaveText(failed);
  await expect.poll(() => checksMade(page)).toHaveLength(2);
  await plan(page, {});
  // The second check was made before the plan changed, so it is refused as well.
  await submit(page);
  await expect(alert(page)).toHaveText(failed);
  await submit(page);
  await expect(page).not.toHaveURL(/\/auth\/login/);
});

test("a check that became old while the page was open is made again", async ({ page }) => {
  await page.clock.install();
  await openSignIn(page);
  await expect.poll(() => checksMade(page)).toHaveLength(1);
  await page.clock.runFor(1_000);
  await page.clock.fastForward("04:00");
  await submit(page);
  await expect.poll(() => checksMade(page)).toHaveLength(2);
  await page.clock.runFor(1_000);
  await expect(page).not.toHaveURL(/\/auth\/login/);
});

test("a browser that blocks the check hears what to do", async ({ page }) => {
  const sent = sentTo(page, "/sessions");
  await page.route(CLOUDFLARE, (route) => route.abort());
  await openSignIn(page);
  await submit(page);
  await expect(alert(page)).toHaveText(blocked);
  expect(sent).toEqual([]);

  // The blocker is switched off: the next press loads the script after all.
  await page.unroute(CLOUDFLARE);
  await submit(page);
  await expect(page).not.toHaveURL(/\/auth\/login/);
});

test("a check that works for nobody asks for patience", async ({ page }) => {
  await page.route("**/api/v1/sessions", (route) =>
    route.fulfill({
      status: 503,
      contentType: "application/problem+json",
      json: { type: "about:blank", title: "Service temporarily unavailable", status: 503, code: "HUMAN_CHECK_UNAVAILABLE" },
    }),
  );
  await openSignIn(page);
  await submit(page);
  await expect(alert(page)).toHaveText(unavailable);
});

for (const theme of ["light", "dark"] as const) {
  test(`when Cloudflare asks something, its box stands above the button at 390 px (${theme})`, async ({ page }) => {
    await page.emulateMedia({ colorScheme: theme });
    await page.setViewportSize({ width: 390, height: 844 });
    await openSignIn(page, { asks: true }, PASSWORD, ADMIN);
    const box = page.getByTestId("human-check");
    const question = box.getByRole("button");
    await expect(question).toBeVisible();

    const [asked, button, field] = await Promise.all([
      question.boundingBox(),
      page.locator('form button[type="submit"]').boundingBox(),
      page.locator("#password").boundingBox(),
    ]);
    expect(asked!.y).toBeGreaterThan(field!.y + field!.height);
    expect(button!.y - (asked!.y + asked!.height)).toBeCloseTo(20, 0);
    expect(asked!.x).toBeGreaterThanOrEqual(button!.x - 1);
    expect(asked!.x + asked!.width).toBeLessThanOrEqual(button!.x + button!.width + 1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)).toBeLessThanOrEqual(1);

    const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
    expect(results.violations.map((violation) => violation.id), JSON.stringify(results.violations, null, 2)).toEqual([]);

    // Pressing the form's button first only waits; the answer to the question sends it.
    await submit(page);
    await question.click();
    await expect(page).not.toHaveURL(/\/auth\/login/);
  });
}

// The sign-in form is above, with an account.
for (const [path, field] of [
  ["/auth/signup", "#password"],
  ["/auth/reset", "#email"],
]) {
  test(`${path} with the box: no accessibility fault, and the keyboard is enough`, async ({ page }) => {
    await page.addInitScript(() => (window.humanCheckPlan = { asks: true }));
    await page.goto(path);
    const question = page.getByTestId("human-check").getByRole("button");
    await page.locator(field).focus();
    await expect(question).toBeVisible();
    for (const theme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme: theme });
      const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
      expect(results.violations.map((violation) => violation.id), theme).toEqual([]);
    }
    const reaches = async (target: ReturnType<Page["locator"]>) => {
      for (let press = 0; press < 5; press += 1) {
        await page.keyboard.press("Tab");
        if (await target.evaluate((element) => element === document.activeElement)) return;
      }
      throw new Error("The keyboard does not reach it in five steps.");
    };
    await reaches(question);
    await page.keyboard.press("Enter");
    await reaches(page.locator('form button[type="submit"]'));
  });
}

test("each form makes a check of its own kind, and one that is sent again makes a new one", async ({ page }) => {
  const accounts = sentTo(page, "/student-registrations");
  await page.goto("/auth/signup");
  await page.locator("#full-name").fill("أحمد علي حسن");
  await page.locator("#email").fill("human-check@example.test");
  await page.locator("#password").fill("a long enough passphrase 42");
  await expect.poll(() => checksMade(page)).toEqual(["signup"]);
  await submit(page);
  await expect(page.getByTestId("code-step")).toBeVisible();
  expect(accounts.filter(Boolean)).toHaveLength(1);

  // Back to the form: the check of the first one is used up.
  await page.getByRole("button", { name: "غيّر الإيميل" }).click();
  await page.locator("#email").fill("human-check-again@example.test");
  await page.locator("#password").fill("a long enough passphrase 42");
  await submit(page);
  await expect(page.getByTestId("code-step")).toBeVisible();
  expect(accounts.filter(Boolean)).toHaveLength(2);
  expect(new Set(await checksMade(page))).toEqual(new Set(["signup"]));
  expect((await checksMade(page)).length).toBeGreaterThanOrEqual(2);

  const resets = sentTo(page, "/password-reset-requests");
  await page.goto("/auth/reset");
  await page.locator("#email").fill("somebody@example.test");
  await submit(page);
  await expect(page.getByTestId("code-step")).toBeVisible();
  expect(resets.filter(Boolean)).toHaveLength(1);
  expect(await checksMade(page)).toEqual(["reset"]);
  // A page that waits for a code has no form to check.
  await page.reload();
  await expect(page.getByTestId("code-step")).toBeVisible();
  await page.waitForTimeout(500);
  expect(await checksMade(page)).toEqual([]);
});
