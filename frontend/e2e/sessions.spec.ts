import { expect, test } from "./test";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/** US8 of 009: an admin sees where their account is open, and closes all of it from one place. */
test("an admin ends their sessions on every device from one of them", async ({ browser }) => {
  test.setTimeout(90_000);
  const mosque = await browser.newContext();
  const phone = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const atMosque = await signInWithSeededSession(mosque, ADMIN);
  await atMosque.goto("/admin/series");
  await expect(atMosque).toHaveURL(/\/admin\/series$/);

  const page = await signInWithSeededSession(phone, ADMIN);
  await page.goto("/admin/settings?tab=admins");
  const rows = page.getByTestId("own-sessions").getByRole("listitem");
  // Other specs may have left sessions of this account open, so there are at least these two.
  expect(await rows.count()).toBeGreaterThanOrEqual(2);
  await expect(rows.filter({ hasText: "الجهاز ده" })).toHaveCount(1);
  await expect(rows.first()).toContainText("الجهاز ده");
  await expect(rows.first()).toContainText(/دخلت .*\d{4}.*آخر استخدام .*\d{4}/);

  // Changing one's mind closes nothing.
  const endAll = page.getByRole("button", { name: "خروج من كل الأجهزة" });
  const question = page.getByRole("dialog");
  await endAll.click();
  await question.getByRole("button", { name: "إلغاء" }).click();
  await expect(question).toHaveCount(0);
  await atMosque.reload();
  await expect(atMosque).toHaveURL(/\/admin\/series$/);

  await endAll.click();
  await question.getByRole("button", { name: "خروج من كل الأجهزة" }).click();
  await expect(page).toHaveURL(/\/auth\/login\?reason=signed-out$/);

  for (const device of [page, atMosque]) {
    await device.goto("/admin/series");
    await expect(device).toHaveURL(/\/auth\/login\?returnTo=/);
  }
  await mosque.close();
  await phone.close();
});

/** Writing a lesson sends nothing until it is saved, so work itself keeps the session open. */
test("an admin at work keeps the session open, and an abandoned page does not", async ({ browser }) => {
  const context = await browser.newContext({ viewport: { width: 1440, height: 500 } });
  const page = await signInWithSeededSession(context, ADMIN);
  await page.clock.install();
  await page.goto("/admin/settings");
  let asked = 0;
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/v1/admin/ping") asked += 1;
  });
  await page.keyboard.press("Shift");
  await page.clock.fastForward("20:00");
  expect(asked).toBe(0);
  const answer = page.waitForResponse((response) => response.url().endsWith("/api/v1/admin/ping"));
  await page.keyboard.press("Shift");
  expect((await answer).status()).toBe(204);
  await page.keyboard.press("Shift");
  expect(asked).toBe(1);

  // The navy column reaches the end of a page that is taller than the screen.
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight));
  const sidebar = await page.getByTestId("admin-sidebar").boundingBox();
  expect(Math.round(sidebar!.y)).toBe(0);
  expect(Math.round(sidebar!.height)).toBeGreaterThanOrEqual(500);
  await context.close();
});
