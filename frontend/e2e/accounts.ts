import { execFileSync } from "child_process";
import fs from "fs";
import { expect, type Page } from "@playwright/test";
import { e2eDatabaseEnvironment, RUN_STATE_FILE_PATH, SEED_BINARY_PATH } from "../src/lib/api/e2e-infrastructure";
import { strings } from "../src/lib/strings";
import { waitForMessageMatching } from "./mailpit";

export type CodeKind = "signup" | "reset";

const words = strings.auth;
const subjects: Record<CodeKind, string> = { signup: "كود تأكيد حسابك", reset: "كود استرجاع كلمة السر" };

let made = 0;
/** An address that no other test and no earlier run has used. */
export const newAddress = (name: string) => `${name}-${Date.now()}-${(made += 1)}@example.test`;

/** The code of the newest email of this kind, as its reader finds it. It stays in memory. */
export async function codeFor(email: string, kind: CodeKind, notThis?: string): Promise<string> {
  const read = (text: string) => text.match(/\b\d{6}\b/)?.[0];
  const mail = await waitForMessageMatching(email, ({ Subject, Text }) => Subject === subjects[kind] && read(Text) !== undefined && read(Text) !== notThis);
  return read(mail.Text)!;
}

/** A code that is not the one. */
export const wrongCode = (code: string, step = 1) => String((Number(code) + step) % 1_000_000).padStart(6, "0");

/** The form that this page waits for a code for. */
export async function challengeOf(page: Page, kind: CodeKind): Promise<string> {
  const kept = await page.evaluate((key) => sessionStorage.getItem(key), `alshimy.code.v1.${kind}`);
  return (JSON.parse(kept!) as { id: string }).id;
}

/** Makes the last code of a form older, as if that much time had gone by: `61s`, `10m`. */
export function ageCode(challenge: string, by: string): void {
  const { dbName } = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8"));
  execFileSync(SEED_BINARY_PATH, ["-age-code", challenge, "-by", by], { env: { ...process.env, ...e2eDatabaseEnvironment(dbName) }, stdio: "pipe" });
}

export const codeField = (page: Page) => page.getByLabel(words.code.label, { exact: true }).or(page.getByLabel(words.code.resetLabel, { exact: true }));

/** The label has a star that a screen reader does not say. */
export const passwordField = (page: Page) => page.locator("#password");

export async function fillSignUp(page: Page, { name, email, password }: { name: string; email: string; password: string }) {
  await page.goto("/auth/signup");
  await page.getByLabel(words.signup.name).fill(name);
  await page.getByLabel(words.signup.email).fill(email);
  await passwordField(page).fill(password);
  await page.getByRole("button", { name: words.signup.submit }).click();
  await expect(codeField(page)).toBeVisible({ timeout: 20_000 });
}

/** Makes an account through the pages, up to the welcome. */
export async function signUp(page: Page, account: { name: string; email: string; password: string }) {
  await fillSignUp(page, account);
  await codeField(page).fill(await codeFor(account.email, "signup"));
  await expect(page.getByTestId("auth-done")).toBeVisible({ timeout: 20_000 });
}

/** «نسيت كلمة السر؟», the code of its email, and the new password. */
export async function setNewPassword(page: Page, email: string, password: string) {
  await page.goto("/auth/reset");
  await page.getByLabel(words.signup.email).fill(email);
  await page.getByRole("button", { name: words.recover.send }).click();
  await expect(codeField(page)).toBeVisible({ timeout: 20_000 });
  await codeField(page).fill(await codeFor(email, "reset"));
  await page.getByLabel(words.recover.next, { exact: true }).fill(password);
  await page.getByLabel(words.recover.repeat).fill(password);
  await page.getByRole("button", { name: words.recover.save }).click();
  await expect(page.getByTestId("auth-done")).toBeVisible({ timeout: 20_000 });
}

export async function signIn(page: Page, email: string, password: string) {
  await page.goto("/auth/login");
  await page.getByLabel(words.signup.email).fill(email);
  await passwordField(page).fill(password);
  await page.getByRole("button", { name: words.login.submit, exact: true }).click();
}

/** Who the cookie of this browser belongs to, or null. */
export async function sessionName(page: Page): Promise<string | null> {
  return page.evaluate(async () => {
    const answer = await fetch("/api/v1/session");
    return answer.ok ? ((await answer.json()).display_name as string) : null;
  });
}
