import type { Page } from "@playwright/test";
import { strings } from "../../src/lib/strings";
import { codeFor, codeField, fillSignUp, signIn } from "../accounts";
import { ADMIN, examinee } from "../session/principals";
import { issueSession, signInWithSeededSession } from "../session/sign-in";
import { ageSignIn, expectNoViolations, paper, phoneOf, requestsOf, words as exam } from "./exam-room";
import { SHUJA } from "./pages";
import { expect, test } from "./test";

/** US11 of 007 — an account goes, with all that belongs to it (FR-012, FR-047, SC-010). Students 13 and 14 belong to this file alone. */

const words = strings.account.remove;
const admin = strings.students;
const PASSWORD = "StudentPassword123!";

const window = (page: Page) => page.getByTestId("delete-account");
const kept = (page: Page) => page.evaluate(() => Object.keys(localStorage).filter((key) => /account|listening|player/.test(key)));

test("a student deletes the account in the middle of an exam, and the address begins anew", async ({ browser }) => {
  test.setTimeout(150_000);
  const who = examinee(13);
  const api = await requestsOf(who);
  await api.submit(await api.begin(SHUJA.slug), 0);
  await api.begin(SHUJA.slug);
  await api.close();
  const other = await phoneOf(browser, who);
  const phone = await phoneOf(browser, who);
  const confirm = window(phone).getByRole("button", { name: words.confirm });
  const password = window(phone).getByLabel(words.password);

  await test.step("the window says what goes, and can be left", async () => {
    await phone.getByRole("button", { name: words.open }).click();
    await expect(window(phone)).toContainText(words.body);
    await expect(window(phone)).toContainText(words.running);
    await expect(password).toBeFocused();
    await expect(confirm).toBeDisabled();
    await expectNoViolations(phone, "the window");
    await window(phone).getByRole("button", { name: strings.account.cancel }).click();
    await expect(window(phone)).toHaveCount(0);
    await expect(phone.getByRole("button", { name: words.open })).toBeFocused();
  });

  await test.step("a wrong password", async () => {
    await phone.getByRole("button", { name: words.open }).click();
    await password.fill("ليست كلمة السر");
    await confirm.click();
    await expect(window(phone).getByText(words.wrong)).toBeVisible();
    await expect(password).toHaveValue("");
    await expect(password).toBeFocused();
    await other.reload();
    await expect(other.getByTestId("account-name")).toBeVisible();
  });

  await test.step("the right one, with the keyboard", async () => {
    await password.fill(PASSWORD);
    await password.press("Enter");
    await expect(phone).toHaveURL("/");
    await expect(phone.getByText(words.done)).toBeVisible();
    expect(await kept(phone)).toEqual([]);
    await expectNoViolations(phone, "the home page afterwards");
    // Said once.
    await phone.reload();
    await expect(phone.getByRole("heading", { level: 1 }).first()).toBeVisible();
    await expect(phone.getByText(words.done)).toHaveCount(0);
  });

  await test.step("the other device is out", async () => {
    await other.goto("/me");
    await expect(other).toHaveURL(/\/auth\/login/);
    expect(() => issueSession(who)).toThrow();
    await signIn(other, who.email, PASSWORD);
    await expect(other.locator("main").getByRole("alert").filter({ hasText: /./ })).toBeVisible();
  });

  await test.step("the same address makes a new account, with nothing in it", async () => {
    await fillSignUp(phone, { name: "هدى فؤاد سالم", email: who.email, password: "a long enough passphrase 42" });
    await codeField(phone).fill(await codeFor(who.email, "signup"));
    await expect(phone.getByTestId("auth-done")).toBeVisible({ timeout: 20_000 });
    await phone.goto("/me");
    await expect(phone.getByTestId("account-name")).toHaveText("هدى فؤاد سالم");
    await expect(phone.getByText(strings.attempt.mine.empty)).toBeVisible();
    await expect(phone.getByText(strings.account.listening.empty)).toBeVisible();
    await phone.goto(`/exams/${SHUJA.slug}`);
    await expect(phone.getByRole("button", { name: exam.start.now })).toBeVisible();
  });
});

test("an admin deletes the account of whoever asks", async ({ browser }) => {
  test.setTimeout(120_000);
  const who = examinee(14);
  const api = await requestsOf(who);
  const running = await api.begin(SHUJA.slug);
  await api.close();
  const phone = await phoneOf(browser, who);
  await phone.goto(`/me/attempts/${running}`);
  await expect(paper(phone)).toBeVisible();

  const page = await signInWithSeededSession(await browser.newContext({ viewport: { width: 1440, height: 900 } }), ADMIN);
  await page.goto(`/admin/students/${who.accountID}`);
  ageSignIn(ADMIN, "11m");
  await page.getByRole("button", { name: admin.remove.button }).click();
  const asked = page.getByTestId("delete-student");
  await expect(asked).toContainText(admin.remove.title("طارق علي فؤاد"));
  await expect(asked).toContainText(admin.remove.body);
  const confirm = asked.getByRole("button", { name: admin.remove.button });
  await confirm.click();
  await asked.getByLabel(admin.again.label).fill(PASSWORD);
  await expectNoViolations(page, "the window of the admin");
  await confirm.click();
  await expect(page).toHaveURL(/\/admin\/settings\?tab=students$/);
  await page.getByRole("searchbox", { name: admin.search }).fill(who.email);
  await page.getByRole("search", { name: admin.searchAria }).getByRole("button").click();
  await expect(page.getByRole("heading", { name: admin.noMatch })).toBeVisible();
  expect((await page.goto(`/admin/students/${who.accountID}`))!.status()).toBe(404);
  await page.goto("/admin");
  await expect(page.getByText("مسح حساب").first()).toBeVisible();
  await expect(page.getByText("طارق علي فؤاد")).toHaveCount(0);

  await phone.goto("/me");
  await expect(phone).toHaveURL(/\/auth\/login/);
});
