import AxeBuilder from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";
import { strings } from "../src/lib/strings";
import { ageCode, challengeOf, codeFor, codeField, fillSignUp, newAddress, passwordField, sessionName, signIn, signUp, wrongCode } from "./accounts";
import { messageCountFor } from "./mailpit";
import { STUDENT } from "./session/principals";
import { expect, test } from "./test";

/**
 * An account and a new password, each with a code from an email (spec 007, US1 and US2): on a phone, and where a person goes
 * through it, with the keyboard only. The codes come from the emails that the worker sent. One network gets 30 codes a day,
 * also here.
 */
test.use({ viewport: { width: 390, height: 844 } });

const words = strings.auth;
const NAME = "سارة أحمد محمود";
const PASSWORD = "a long enough passphrase 42";

const said = (page: Page) => page.locator("main").getByRole("alert").filter({ hasText: /./ });

/** Goes with Tab until the focus is there. */
async function tabTo(page: Page, target: Locator, most = 14) {
  for (let press = 0; press <= most; press += 1) {
    if ((await target.count()) === 1 && (await target.evaluate((element) => element === document.activeElement))) return;
    await page.keyboard.press("Tab");
  }
  throw new Error(`The keyboard does not reach it in ${most} steps.`);
}

/** No fault for a screen reader, nothing beside the page, in both themes. */
async function clean(page: Page, state: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(results.violations.map(({ id, nodes }) => `${id}: ${nodes[0].html}`), `${state}, ${colorScheme}`).toEqual([]);
  }
  await page.emulateMedia({ colorScheme: null });
  expect(await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth), state).toBeLessThanOrEqual(1);
}

test("signing up with the keyboard only: the form, the code, and on to the page before", async ({ page }) => {
  const email = newAddress("sara");
  await page.goto("/auth/signup?returnTo=%2Fseries");
  const name = page.getByLabel(words.signup.name);
  const hint = page.locator("#full-name-hint");
  const submit = page.getByRole("button", { name: words.signup.submit });
  await expect(hint).toHaveText(words.signup.nameHint.empty);

  // Sent empty: each field says what it misses, and the focus is on the first.
  await tabTo(page, submit);
  await page.keyboard.press("Enter");
  await expect(name).toBeFocused();
  await expect(page.locator("#email-error")).toHaveText(strings.public.ask.wrong.noEmail);
  await expect(page.locator("#password-error")).toHaveText(words.common.passwordShort);
  await expect(said(page)).toHaveText(words.signup.noName);
  await clean(page, "the form with its mistakes");

  await page.keyboard.type("Sara");
  await expect(page.locator("#full-name-error")).toHaveText(words.signup.nameHint.letters);
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("سارة  أحمد");
  await expect(hint).toHaveText("محتاجين الاسم الثلاثي: اسمك واسم الأب واسم الجد. (2 من 3)");
  await page.keyboard.type(" محمود");
  await expect(hint).toHaveText(words.signup.nameHint.fits);
  await expect(said(page)).toHaveCount(0);

  // A slip in the address is asked about, and one press puts it right.
  await page.keyboard.press("Tab");
  await page.keyboard.type("sara@gmial.com");
  await page.keyboard.press("Tab");
  const slip = page.getByRole("button", { name: "تقصد sara@gmail.com؟" });
  await expect(slip).toBeVisible();
  await page.keyboard.press("Shift+Tab");
  await expect(slip).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page.locator("#email")).toBeFocused();
  await expect(page.locator("#email")).toHaveValue("sara@gmail.com");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type(email);
  await page.keyboard.press("Tab");
  await page.keyboard.type(PASSWORD);
  await page.keyboard.press("Enter");

  // The code, in the same page and without another address.
  await expect(codeField(page)).toBeFocused({ timeout: 20_000 });
  expect(new URL(page.url()).pathname + new URL(page.url()).search).toBe("/auth/signup?returnTo=%2Fseries");
  await expect(page.getByTestId("code-masked")).toHaveText("sa***@e***.test");
  await expect(page.getByTestId("code-wait")).toHaveText(/^موصلكش؟ تقدر تطلب كود جديد بعد [01]:\d\d$/);
  // For everybody, so it says nothing about this address (D1).
  await expect(page.getByTestId("code-step")).toContainText("لو الإيميل ده عليه حساب قبل كده، مش هيوصلك كود. ادخل بكلمة السر أو استرجعها.");
  await clean(page, "waiting for the code");
  expect(await sessionName(page), "nobody is signed in before the code").toBeNull();
  // The sixth digit sends by itself.
  await page.keyboard.type(await codeFor(email, "signup"));

  await expect(page.getByRole("heading", { level: 1 })).toHaveText(words.signup.done.title, { timeout: 20_000 });
  await expect(page.getByTestId("auth-done")).toContainText("أهلًا سارة");
  await clean(page, "the welcome");
  expect(await sessionName(page)).toBe(NAME);
  expect(await page.evaluate(() => sessionStorage.length), "nothing of the form stays in the browser").toBe(0);
  await tabTo(page, page.getByRole("link", { name: words.signup.done.back }));
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/series$/);

  // Whoever is signed in already goes on at once, also after a reload of the whole page.
  await page.goto("/auth/login?returnTo=%2Fschedule");
  await expect(page).toHaveURL(/\/schedule$/);
});

test("the page survives a look into the mail app, and understands a pasted code in Arabic digits", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const email = newAddress("omar");
  await fillSignUp(page, { name: "عمر خالد حسن", email, password: PASSWORD });
  const code = await codeFor(email, "signup");
  await page.reload();
  await expect(codeField(page)).toBeFocused();
  await expect(page.getByTestId("code-masked")).toHaveText("om***@e***.test");
  // What is kept for this has no name, no password and no whole address in it.
  const kept = await page.evaluate(() => JSON.stringify({ ...sessionStorage, ...localStorage }));
  for (const secret of [PASSWORD, "عمر", email, code]) expect(kept).not.toContain(secret);

  const arabic = [...code].map((digit) => "٠١٢٣٤٥٦٧٨٩"[Number(digit)]).join("");
  await page.evaluate((text) => navigator.clipboard.writeText(text), ` ${arabic.slice(0, 3)} - ${arabic.slice(3)}\u200f `);
  await page.keyboard.press("ControlOrMeta+v");
  await expect(page.getByTestId("auth-done")).toContainText("أهلًا عمر", { timeout: 20_000 });
  // Without a page before, on to the account.
  await expect(page.getByTestId("auth-done").getByRole("link")).toHaveCount(1);
  await expect(page.getByTestId("auth-done").getByRole("link")).toHaveText(words.signup.done.account);
});

test("five wrong codes end a code, and the next one works", async ({ page }) => {
  const email = newAddress("mona");
  await page.clock.install();
  await fillSignUp(page, { name: "منى سالم علي", email, password: PASSWORD });
  const code = await codeFor(email, "signup");
  const confirm = page.getByRole("button", { name: words.code.submit, exact: true });

  // Fewer than six digits are no try.
  await codeField(page).fill("12");
  await confirm.click();
  await expect(said(page)).toHaveText(words.code.six);

  const left = ["4 محاولات", "3 محاولات", "محاولتين", "محاولة واحدة"];
  for (const [place, tries] of left.entries()) {
    await codeField(page).fill(wrongCode(code, place + 1));
    // By itself once; after that the button sends.
    if (place > 0) await confirm.click();
    await expect(said(page)).toHaveText(`الكود مش صح. باقي لك ${tries}.`);
    await expect(codeField(page)).toHaveValue("");
  }
  await clean(page, "a wrong code");
  // The number of tries survives a reload, as the server counts on.
  await page.reload();
  await codeField(page).fill(wrongCode(code, 5));
  await expect(said(page)).toHaveText(words.code.stopped);
  await expect(confirm).toBeDisabled();
  // That the right one comes too late is in the tests of the API: one form may send six codes a minute, and this test does.

  ageCode(await challengeOf(page, "signup"), "61s");
  // The page still counts the minute that it was told.
  await expect(page.getByTestId("code-wait")).toBeVisible();
  const again = page.getByRole("button", { name: words.code.again });
  await expect(again).toHaveCount(0);
  await page.clock.fastForward("01:01");
  await again.click();
  await expect(page.getByRole("status").filter({ hasText: words.code.sentAgain })).toBeVisible();
  await expect(page.getByTestId("code-masked"), "the answer names no address, and the page keeps its own").toHaveText("mo***@e***.test");
  await codeField(page).fill(await codeFor(email, "signup", code));
  await expect(page.getByTestId("auth-done")).toBeVisible({ timeout: 20_000 });
});

test("a form of a stranger for my address gives them nothing", async ({ page, browser }) => {
  const email = newAddress("huda");
  const stranger = await (await browser.newContext()).newPage();
  await fillSignUp(stranger, { name: "حد غريب تاني", email, password: "picked by a stranger 77" });
  const theirs = await codeFor(email, "signup");

  await fillSignUp(page, { name: "هدى أحمد سالم", email, password: PASSWORD });
  const mine = await codeFor(email, "signup", theirs);
  // The code of their form is none for mine.
  await codeField(page).fill(theirs);
  await expect(said(page)).toHaveText("الكود مش صح. باقي لك 4 محاولات.");
  await codeField(page).fill(mine);
  await page.getByRole("button", { name: words.code.submit, exact: true }).click();
  await expect(page.getByTestId("auth-done")).toContainText("أهلًا هدى", { timeout: 20_000 });

  // The account is there now, with my name and my password. Their form goes on as if nothing had happened, and leads nowhere.
  await codeField(stranger).fill(theirs);
  await expect(said(stranger)).toHaveText("الكود مش صح. باقي لك 4 محاولات.");
  await signIn(stranger, email, "picked by a stranger 77");
  await expect(said(stranger)).toHaveText(words.login.failed);
  await signIn(stranger, email, PASSWORD);
  await expect(stranger).not.toHaveURL(/auth\/login/);
  expect(await sessionName(stranger)).toBe("هدى أحمد سالم");
  await stranger.context().close();
});

test("an address with an account and one without look the same, and only one of them gets an email", async ({ page }) => {
  const before = await messageCountFor(STUDENT.email);
  /** What stands on the step with the code, without what the address and the clock put there. */
  const looks = async () => (await page.getByTestId("code-step").innerText()).replace(/\S+\*\*\*@\S+/, "…").replace(/\d:\d\d/, "…");

  const unknown = newAddress("salma");
  await fillSignUp(page, { name: "سلمى خالد عمر", email: unknown, password: PASSWORD });
  const forNew = await looks();
  await page.context().clearCookies();
  await page.evaluate(() => sessionStorage.clear());
  await fillSignUp(page, { name: "سلمى خالد عمر", email: STUDENT.email, password: PASSWORD });
  expect(await looks()).toBe(forNew);
  await codeField(page).fill("123456");
  await expect(said(page)).toHaveText("الكود مش صح. باقي لك 4 محاولات.");
  await expect(page.getByRole("link", { name: words.code.known.signIn })).toHaveAttribute("href", "/auth/login");
  await expect(page.getByRole("link", { name: words.code.known.reset })).toHaveAttribute("href", "/auth/reset");

  const reset = async (email: string) => {
    await page.evaluate(() => sessionStorage.clear());
    await page.goto("/auth/reset");
    await page.getByLabel(words.signup.email).fill(email);
    await page.getByRole("button", { name: words.recover.send }).click();
    await expect(codeField(page)).toBeVisible({ timeout: 20_000 });
    return looks();
  };
  const nobody = newAddress("nobody");
  expect(await reset(nobody)).toBe(await reset(unknown));
  // The worker has sent the first one's email by now, so it had time for these.
  await codeFor(unknown, "signup");
  await page.waitForTimeout(2_000);
  expect(await messageCountFor(STUDENT.email)).toBe(before);
  expect(await messageCountFor(nobody)).toBe(0);
});

test("a pasted address with direction marks is shown masked and whole", async ({ page }) => {
  for (const [typed, masked] of [
    [`\u200f${newAddress("reem")}\u200e`, "re***@e***.test"],
    [`\u202b${newAddress("ali")}\u202c`, "al***@e***.test"],
  ]) {
    await page.evaluate(() => sessionStorage.clear()).catch(() => undefined);
    await fillSignUp(page, { name: NAME, email: typed, password: PASSWORD });
    const shown = await page.getByTestId("code-masked").textContent();
    expect(shown).toBe(masked);
    expect(shown, "a mark that nobody sees, or half of one").toMatch(/^[\x21-\x7e]+$/);
  }
  // Inside the address it is a mistake, and nothing is sent.
  await page.getByRole("button", { name: words.code.otherEmail }).click();
  await expect(page.getByLabel(words.signup.email)).toBeFocused();
  await expect(page.getByLabel(words.signup.name), "the form is as it was").toHaveValue(NAME);
  await expect(passwordField(page), "but for the password").toHaveValue("");
  await page.getByLabel(words.signup.email).fill("re\u200fem@example.test");
  await passwordField(page).fill(PASSWORD);
  await page.getByRole("button", { name: words.signup.submit }).click();
  await expect(page.locator("#email-error")).toHaveText(strings.public.ask.wrong.email);
});

test("when the day's emails are used up, the forms say so before anything is typed", async ({ page }) => {
  const sentence = "وصلنا لحد الإيميلات النهارده. جرّب بعد الساعة 2:00 ص.";
  const until = "2026-12-02T00:00:00Z";
  await page.route("**/api/v1/session/bootstrap", async (route) => {
    const answer = await route.fetch();
    await route.fulfill({ response: answer, json: { ...(await answer.json()), email_until: until } });
  });
  await page.route(/\/api\/v1\/(student-registrations|password-reset-requests)$/, (route) =>
    route.fulfill({
      status: 503,
      contentType: "application/problem+json",
      headers: { "Retry-After": "3600" },
      json: { type: "about:blank", title: "The day's emails are used up", status: 503, code: "EMAIL_DAY_FULL", resume_at: until },
    }),
  );
  await page.goto("/auth/signup");
  await expect(page.getByRole("status").filter({ hasText: sentence })).toBeVisible();
  await clean(page, "the day is full");
  await page.getByLabel(words.signup.name).fill(NAME);
  await page.getByLabel(words.signup.email).fill(newAddress("late"));
  await passwordField(page).fill(PASSWORD);
  await page.getByRole("button", { name: words.signup.submit }).click();
  await expect(said(page)).toHaveText(sentence);
  // Nothing of the form is lost.
  await expect(page.getByLabel(words.signup.name)).toHaveValue(NAME);
  await expect(passwordField(page)).toHaveValue(PASSWORD);

  await page.goto("/auth/reset");
  await expect(page.getByRole("status").filter({ hasText: sentence })).toBeVisible();
});

test("a new password in three steps with the keyboard only; every open device is signed out", async ({ page, browser }) => {
  const email = newAddress("yasmin");
  const phone = await (await browser.newContext()).newPage();
  await signUp(phone, { name: "ياسمين علي حسن", email, password: PASSWORD });
  const chosen = "another passphrase 91";

  await page.goto("/auth/login?returnTo=%2Fschedule");
  await tabTo(page, page.getByRole("link", { name: words.login.forgot }));
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/auth\/reset\?returnTo=%2Fschedule$/);
  const steps = page.getByRole("list", { name: words.page.steps }).locator('[aria-current="step"]');
  await expect(steps).toHaveText("الإيميل");
  await tabTo(page, page.locator("#email"));
  await page.keyboard.type(email);
  await page.keyboard.press("Enter");

  await expect(codeField(page)).toBeFocused({ timeout: 20_000 });
  await expect(steps).toHaveText("الكود");
  await expect(page.getByTestId("code-masked")).toHaveText("ya***@e***.test");
  await clean(page, "the code of a new password");
  const code = await codeFor(email, "reset");
  // Three tries here.
  await page.keyboard.type(wrongCode(code));
  await expect(said(page)).toHaveText("الكود مش صح. باقي لك محاولتين.");
  await page.keyboard.type(code);
  await page.keyboard.press("Enter");

  const next = page.getByLabel(words.recover.next, { exact: true });
  await expect(next).toBeFocused({ timeout: 20_000 });
  await expect(steps).toHaveText("كلمة السر");
  await page.keyboard.type("short");
  await expect(page.locator("#new-password-hint")).toHaveText(words.common.passwordStillShort);
  await page.keyboard.press("Enter");
  await expect(page.locator("#new-password-error")).toHaveText(words.common.passwordShort);
  await expect(next).toBeFocused();
  // Only the server knows the easy ones.
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type("password");
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await page.keyboard.type("passwords");
  await page.keyboard.press("Enter");
  await expect(page.locator("#new-password-again-error")).toHaveText(words.common.passwordMismatch);
  await page.keyboard.press("Backspace");
  await page.keyboard.press("Enter");
  await expect(page.locator("#new-password-error")).toHaveText(words.common.passwordEasy);
  await expect(next).toBeFocused();
  await clean(page, "a refused password");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type(chosen);
  await page.keyboard.press("Tab");
  await page.keyboard.press("Tab");
  await page.keyboard.press("ControlOrMeta+a");
  await page.keyboard.type(chosen);
  await page.keyboard.press("Enter");

  await expect(page.getByTestId("auth-done")).toContainText(words.recover.done.changed, { timeout: 20_000 });
  await clean(page, "the changed password");
  expect(await sessionName(page), "a new password signs nobody in").toBeNull();
  expect(await sessionName(phone), "and ends what was open").toBeNull();
  await tabTo(page, page.getByRole("link", { name: words.recover.done.signIn, exact: true }));
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/auth\/login\?returnTo=%2Fschedule$/);
  await tabTo(page, page.locator("#email"));
  await page.keyboard.type(email);
  await tabTo(page, page.locator("#password"));
  await page.keyboard.type(chosen);
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/schedule$/, { timeout: 20_000 });
  await phone.context().close();
});

test("a reload in the last step of a new password starts again: the right to change it is kept nowhere", async ({ page }) => {
  const email = newAddress("karim");
  await signUp(page, { name: "كريم سالم أحمد", email, password: PASSWORD });
  await page.context().clearCookies();
  await page.goto("/auth/reset");
  await page.getByLabel(words.signup.email).fill(email);
  await page.getByRole("button", { name: words.recover.send }).click();
  await expect(codeField(page)).toBeVisible({ timeout: 20_000 });
  await codeField(page).fill(await codeFor(email, "reset"));
  await expect(page.getByLabel(words.recover.next, { exact: true })).toBeVisible({ timeout: 20_000 });
  expect(await page.evaluate(() => sessionStorage.length)).toBe(0);
  await page.reload();
  await expect(page.getByRole("button", { name: words.recover.send })).toBeVisible();
  await expect(page.getByLabel(words.recover.next, { exact: true })).toHaveCount(0);
});

test("an address of another site is never followed, and the pages of the old links are gone", async ({ page }) => {
  for (const evil of ["https://evil.example/", "//evil.example", "/\\evil.example", "/auth/reset"]) {
    await page.goto(`/auth/login?returnTo=${encodeURIComponent(evil)}`);
    const links = page.locator("main a");
    await expect(links).not.toHaveCount(0);
    for (const href of await links.evaluateAll((all) => all.map((link) => (link as HTMLAnchorElement).getAttribute("href")))) {
      expect(href).not.toContain("returnTo");
      expect(href).toMatch(/^\/(auth\/(login|signup|reset))?$/);
    }
  }
  await signIn(page, STUDENT.email, "StudentPassword123!");
  await expect(page).toHaveURL((url) => url.host === new URL(page.url()).host && !url.pathname.startsWith("/auth"));

  for (const old of ["/auth/reset/confirm", "/auth/verify-email", "/auth/verify-email/request", "/auth/verify-email/result"]) {
    expect((await page.request.get(old)).status(), old).toBe(404);
  }
});
