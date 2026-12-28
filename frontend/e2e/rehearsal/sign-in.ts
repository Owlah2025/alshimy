import type { Page } from "@playwright/test";

/** The one admin of the rehearsal (`deploy/test/rehearsal-server.sh`, part `admin`), who signs in through Cloudflare's real check. */
export const FIRST_PASSWORD = process.env.REHEARSAL_FIRST_PASSWORD!;
export const PASSWORD = process.env.REHEARSAL_PASSWORD!;

export async function signIn(page: Page, password: string) {
  await page.goto("/auth/login");
  await page.locator("#email").fill(process.env.REHEARSAL_EMAIL!);
  await page.locator("#password").fill(password);
  await page.getByRole("button", { name: "دخول", exact: true }).click();
}
