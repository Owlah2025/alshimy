import { expect, test } from "@playwright/test";
import { waitForMessageMatching } from "./mailpit";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/** US5 — the site's identity, its channels, and who else is an admin (T046; quickstart §6). */

const MOSQUE_LINE = "دروس ومحاضرات مسجد الدفراوي";

test("a new mosque line and YouTube link show in the header's menu and the footer on the next page load", async ({ context }) => {
  test.setTimeout(90_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });
  const visitor = await context.browser()!.newContext({ viewport: { width: 1440, height: 900 } });
  const site = await visitor.newPage();
  const footer = site.getByTestId("site-footer");
  await site.goto("/");
  await expect(footer.getByText(`${MOSQUE_LINE}.`)).toBeVisible();
  await expect(footer.getByRole("link", { name: "يوتيوب" })).toHaveCount(0);

  await page.goto("/admin/settings");
  const save = page.getByRole("button", { name: "حفظ التغييرات" });
  await page.getByLabel("المسجد").fill("سطر مسجد للاختبار");

  // Unsaved changes are asked about before another tab replaces them.
  const tabs = page.getByRole("navigation", { name: "أقسام الإعدادات" });
  await tabs.getByRole("link", { name: "القنوات" }).click();
  const question = page.getByRole("dialog");
  await expect(question).toBeVisible();
  await question.getByRole("button", { name: "إلغاء" }).click();
  await save.click();
  await expect(page.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");

  await tabs.getByRole("link", { name: "القنوات" }).click();
  await expect(page).toHaveURL(/tab=channels$/);
  const youtube = page.getByLabel("قناة يوتيوب");
  await youtube.fill("http://www.youtube.com/@example");
  await save.click();
  await expect(page.getByText("ده مش رابط صحيح. لازم يبدأ بـ https://")).toBeVisible();
  await expect(youtube).toHaveAttribute("aria-invalid", "true");
  await youtube.fill("https://www.youtube.com/@example");
  await save.click();
  await expect(page.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");

  await site.goto("/");
  await expect(footer.getByText("سطر مسجد للاختبار.")).toBeVisible();
  const link = footer.getByRole("link", { name: "يوتيوب" }).filter({ visible: true });
  await expect(link).toHaveAttribute("href", "https://www.youtube.com/@example");
  await expect(footer.getByRole("link", { name: "فيسبوك" })).toHaveCount(0);
  await site.setViewportSize({ width: 390, height: 844 });
  await site.getByTestId("menu-button").click();
  await expect(site.getByTestId("menu-drawer").getByText("سطر مسجد للاختبار")).toBeVisible();

  // Taking the link away hides it again, and the seeded values are back for the suites that follow.
  await youtube.fill("");
  await save.click();
  await expect(page.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");
  await tabs.getByRole("link", { name: "عام" }).click();
  await page.getByLabel("المسجد").fill(MOSQUE_LINE);
  await save.click();
  await expect(page.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");
  await site.setViewportSize({ width: 1440, height: 900 });
  await site.goto("/");
  await expect(footer.getByText(`${MOSQUE_LINE}.`)).toBeVisible();
  await expect(footer.getByRole("link", { name: "يوتيوب" })).toHaveCount(0);
  await visitor.close();
});

test("a listed email becomes an admin by signing up, the list stops at four, and removal shuts them out at once", async ({ context }) => {
  test.setTimeout(120_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto("/admin/settings?tab=admins");
  const list = page.getByTestId("admins-list");
  const count = page.getByTestId("admins-count");
  const email = page.getByLabel("إضافة أدمن بالإيميل");
  const add = page.getByRole("button", { name: "إضافة", exact: true });
  const notice = page.getByTestId("notice");
  await expect(count).toHaveText("2 من 4");
  await expect(list.getByText("مكان فاضي")).toHaveCount(2);

  await email.fill("not-an-email");
  await add.click();
  await expect(page.getByText("اكتب إيميل صحيح الأول.")).toBeVisible();
  await email.fill(ADMIN.email);
  await add.click();
  await expect(page.getByText("الإيميل ده موجود في القائمة بالفعل.")).toBeVisible();

  const newcomer = `new-admin-${Date.now()}@example.test`;
  await email.fill(newcomer);
  await add.click();
  await expect(notice).toContainText("هياخد الصلاحية أول ما يعمل حساب");
  const row = list.getByRole("listitem").filter({ hasText: newcomer });
  await expect(row).toContainText("مستني يعمل حساب");

  await email.fill("fourth@example.test");
  await add.click();
  await expect(count).toHaveText("4 من 4");
  await expect(page.getByText("وصلت للحد: 4 مديرين. شيل واحد عشان تضيف غيره.")).toBeVisible();
  await expect(email).toHaveCount(0);

  // The server holds the same rules when the screen is not asked.
  const refusal = (method: string, path: string, body?: unknown) =>
    page.evaluate(
      async ([method, path, body]) => {
        const session = await (await fetch("/api/v1/session")).json();
        const response = await fetch(`/api/v1/admin/admins${path}`, {
          method: method as string,
          headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrf_token },
          body: body ? JSON.stringify(body) : undefined,
        });
        return `${response.status} ${(await response.json()).code}`;
      },
      [method, path, body] as const,
    );
  expect(await refusal("POST", "", { email: "fifth@example.test" })).toBe("409 ADMIN_LIMIT");
  expect(await refusal("DELETE", `/${ADMIN.email}`)).toBe("409 CANNOT_REMOVE_SELF");
  await expect(list.getByRole("listitem").filter({ hasText: ADMIN.email }).first().getByRole("button")).toHaveCount(0);

  const visitor = await context.browser()!.newContext({ viewport: { width: 1440, height: 900 } });
  const theirs = await visitor.newPage();
  await theirs.goto("/auth/signup");
  await theirs.locator("#display-name").fill("مشرف للاختبار");
  await theirs.locator("#email").fill(newcomer);
  await theirs.locator("#password").fill("a long enough passphrase 42");
  await theirs.getByRole("button", { name: "إنشاء الحساب" }).click();
  await expect(theirs).toHaveURL(/\/auth\/verify-email/);
  const message = await waitForMessageMatching(newcomer, (mail) => /\b\d{6}\b/.test(mail.Text));
  const code = message.Text.match(/\b\d{6}\b/)![0];
  await theirs.locator('input[autocomplete="one-time-code"]').first().fill(code);
  const confirm = theirs.locator('button[type="submit"]');
  if (await confirm.isEnabled().catch(() => false)) await confirm.click().catch(() => undefined);
  await expect(theirs).not.toHaveURL(/verify-email/, { timeout: 20_000 });
  await theirs.goto("/admin/settings?tab=admins");
  await expect(theirs.getByTestId("admins-list").getByRole("listitem").filter({ hasText: newcomer })).toContainText("(أنت)");

  // They keep the page open while the first admin removes them: their next request is refused.
  await page.reload();
  await expect(row).toContainText("مفعّل");
  await row.getByRole("button", { name: `شيل ${newcomer}` }).click();
  await page.getByRole("dialog").getByRole("button", { name: "شيل" }).click();
  await expect(notice).toHaveText(`اتشال ${newcomer} من المديرين.`);
  await expect(count).toHaveText("3 من 4");

  await theirs.getByRole("button", { name: "شيل fourth@example.test" }).click();
  await theirs.getByRole("dialog").getByRole("button", { name: "شيل" }).click();
  await expect(theirs.getByRole("dialog").getByRole("alert")).toHaveText("جلستك انتهت. سجّل الدخول تاني.");
  await theirs.goto("/admin/settings");
  await expect(theirs).toHaveURL(/\/auth\/login/);
  await visitor.close();

  // The list is as it was for the suites that follow.
  await list.getByRole("button", { name: "شيل fourth@example.test" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "شيل" }).click();
  await expect(count).toHaveText("2 من 4");
});
