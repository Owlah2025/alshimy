import { execFileSync } from "child_process";
import fs from "fs";
import type { Page } from "@playwright/test";
import { test, expect } from "./test";
import {
  e2eDatabaseEnvironment,
  SEED_BINARY_PATH,
  RUN_STATE_FILE_PATH,
} from "../src/lib/api/e2e-infrastructure";

/**
 * Mandatory password change — launch-blocking remediation acceptance.
 *
 * `cmd/bootstrap-admin` creates the first admin with a CHANGE_REQUIRED
 * credential and prints "the first sign-in must change it". Without a screen to
 * do that with, login succeeds, the session resolves, and then every privileged
 * request answers 403 PASSWORD_CHANGE_REQUIRED — permanently.
 *
 * These cases drive the whole recovery through the real browser: sign in with
 * the temporary password, land on the mandatory change screen, confirm the
 * account is still refused admin work before the change, change the password,
 * and confirm the credential reached ACTIVE and the account can now do admin
 * work.
 *
 * Nothing here writes SQL. The credential state is read back through the
 * seeder's read-only query verb, so reaching ACTIVE is something the product
 * did, not something the test arranged.
 */

const RESTRICTED_ADMIN = {
  email: "bootstrap-admin@example.test",
  accountID: "a0000000-0000-0000-0000-000000000010",
};

/** The throwaway fixture password every seeded Account is created with. */
const TEMPORARY_PASSWORD = "StudentPassword123!";

/** Reads the Account's credential state without mutating anything. */
function credentialState(email: string): string {
  if (!fs.existsSync(RUN_STATE_FILE_PATH)) {
    throw new Error(`E2E run state is missing at ${RUN_STATE_FILE_PATH}.`);
  }
  const state = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8"));
  const output = execFileSync(
    SEED_BINARY_PATH,
    ["-query-credential-state", "-email", email],
    {
      env: { ...process.env, ...e2eDatabaseEnvironment(state.dbName) },
      encoding: "utf-8",
    },
  );
  return JSON.parse(output.trim()).credential_state;
}

/** Signs in through the real login form, exactly as a person would. */
async function signIn(page: Page, email: string, password: string) {
  await page.goto("/auth/login");
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(password);
  await page.getByRole("button", { name: "تسجيل الدخول" }).click();
}

/**
 * Asks the API for something only an unrestricted admin may have, through the
 * browser's own session, and reports the status. `GET /api/v1/admin/ping`
 * answers 204 to an admin and refuses everyone else (`contracts/http-api.md`).
 */
async function privilegedRequestStatus(page: Page, path: string) {
  return page.evaluate(async (target) => {
    const response = await fetch(target, {
      credentials: "same-origin",
      cache: "no-store",
      headers: { Accept: "application/json, application/problem+json" },
    });
    return response.status;
  }, path);
}

test.describe("S13 mandatory password change", () => {
  test("the bootstrap admin escapes CHANGE_REQUIRED entirely in the browser", async ({
    browser,
  }) => {
    const context = await browser.newContext();
    const page = await context.newPage();

    // Precondition: the Account really is in the state bootstrap-admin leaves.
    expect(credentialState(RESTRICTED_ADMIN.email)).toBe("CHANGE_REQUIRED");

    await signIn(page, RESTRICTED_ADMIN.email, TEMPORARY_PASSWORD);

    // Signing in does not drop the admin into an area that only 403s; it lands
    // on the one screen that resolves the state.
    await expect(page).toHaveURL(/\/auth\/password-change/);
    await expect(page.getByTestId("password-change-current")).toBeVisible();
    await expect(page.getByTestId("password-change-new")).toBeVisible();
    await expect(page.getByTestId("password-change-confirm")).toBeVisible();

    // Before the change the admin still holds no admin authority. The screen is
    // a route out of the restriction, not a relaxation of it.
    expect(await privilegedRequestStatus(page, "/api/v1/admin/ping")).toBe(403);
    expect(credentialState(RESTRICTED_ADMIN.email)).toBe("CHANGE_REQUIRED");

    // A privileged surface reached directly is bounced back here rather than
    // rendering a screen full of refusals.
    await page.goto("/admin");
    await expect(page).toHaveURL(/\/auth\/password-change/);

    // The wrong current password is refused, and changes nothing.
    await page.getByTestId("password-change-current").fill("not the current password");
    await page.getByTestId("password-change-new").fill("a brand new launch passphrase 9");
    await page.getByTestId("password-change-confirm").fill("a brand new launch passphrase 9");
    await page.getByTestId("password-change-submit").click();
    await expect(page.getByTestId("password-change-error")).toBeVisible();
    await expect(page).toHaveURL(/\/auth\/password-change/);
    expect(credentialState(RESTRICTED_ADMIN.email)).toBe("CHANGE_REQUIRED");

    // The real change.
    await page.getByTestId("password-change-current").fill(TEMPORARY_PASSWORD);
    await page.getByTestId("password-change-new").fill("a brand new launch passphrase 9");
    await page.getByTestId("password-change-confirm").fill("a brand new launch passphrase 9");
    await page.getByTestId("password-change-submit").click();

    // Redirected off the change screen to the admin area. /admin itself only
    // leads on to the lessons, so the address at the end is this one.
    await expect(page).toHaveURL(/\/admin\/series$/);

    // The credential really moved, in the database, because the product moved
    // it — no SQL was written by this test.
    expect(credentialState(RESTRICTED_ADMIN.email)).toBe("ACTIVE");

    // And the authority is real: the same requests that were refused minutes
    // ago now succeed on the rotated session.
    expect(await privilegedRequestStatus(page, "/api/v1/admin/ping")).toBe(204);

    // Finally, the credential itself changed hands: the temporary password no
    // longer authenticates and the chosen one does, signing in unrestricted.
    // This runs in the same case rather than a later one so the journey never
    // depends on another test having gone first.
    const second = await browser.newContext();
    const secondPage = await second.newPage();

    await signIn(secondPage, RESTRICTED_ADMIN.email, TEMPORARY_PASSWORD);
    await expect(
      secondPage.getByText("البريد الإلكتروني أو كلمة المرور غير صحيح."),
    ).toBeVisible();
    await expect(secondPage).toHaveURL(/\/auth\/login/);

    await secondPage.locator("#password").fill("a brand new launch passphrase 9");
    await secondPage.getByRole("button", { name: "تسجيل الدخول" }).click();

    // Asserted as a positive: leaving the sign-in screen is what proves the new
    // password authenticates. A "not on the change screen" check would have
    // passed just as happily on a failed login that never left /auth/login.
    await expect(secondPage).not.toHaveURL(/\/auth\/login/);
    await expect(secondPage).not.toHaveURL(/\/auth\/password-change/);
    expect(await privilegedRequestStatus(secondPage, "/api/v1/admin/ping")).toBe(204);

    await second.close();
    await context.close();
  });
});
