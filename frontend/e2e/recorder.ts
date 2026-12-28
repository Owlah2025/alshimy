import fs from "fs";
import path from "path";
import { expect, type BrowserContext, type Page } from "@playwright/test";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { readPage } from "./test";

/** Chromium's own invented microphone: it beeps once a second and is always allowed, except by the page's own header. */
export const INVENTED_MICROPHONE = ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"];

const caddyfile = fs.readFileSync(path.join(__dirname, "../../deploy/caddy/Caddyfile"), "utf-8");
/** What the server says about the microphone. */
export const POLICY = /^\s*Permissions-Policy "(.+)"$/m.exec(caddyfile)?.[1] ?? "";

/** Signs in on pages that carry the server's word about the microphone. */
export async function signInToRecord(context: BrowserContext, policy = POLICY): Promise<Page> {
  await context.route(/\/admin(\/|\?|$)/, async (route) => {
    if (route.request().resourceType() !== "document") return route.fallback();
    const response = await readPage(route);
    await route.fulfill({ response, headers: { ...response.headers(), "permissions-policy": policy } });
  });
  // Chromium does not know where a page came from that a test hands it, and asks before it may talk to this machine.
  await context.grantPermissions(["local-network-access"]);
  return signInWithSeededSession(context, ADMIN);
}

export const recorder = (page: Page) => page.getByTestId("recorder");
export const record = (page: Page) => recorder(page).getByRole("button", { name: "سجّل صوت" });
export const stop = (page: Page) => recorder(page).getByRole("button", { name: /^إيقاف · / });
export const ready = (page: Page) => recorder(page).getByText("جاهز", { exact: true });

export async function speak(page: Page, seconds: number): Promise<void> {
  await record(page).click();
  await expect(stop(page)).toContainText(`0:0${seconds}`);
}

/** Presses play and waits until something of it was heard. */
export async function hear(page: Page): Promise<void> {
  const audio = page.locator("audio").first();
  await page.getByRole("button", { name: /^(اسمع التسجيل|تشغيل)$/ }).first().click();
  await expect.poll(() => audio.evaluate((element: HTMLAudioElement) => element.currentTime)).toBeGreaterThan(0.3);
}
