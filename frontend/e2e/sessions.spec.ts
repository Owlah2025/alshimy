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
