import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { signedInAdmin } from "./public/admin-api";
import { askAs, moveQuestion } from "./questions";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { expect, test } from "./test";

/** 006, US3 — «الأسئلة» of the panel at the size of a phone (Admin artboard; D12, D13; FR-006, FR-011, FR-016). */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 } });

const lines = (page: Page) => page.getByTestId("question-line");
const tab = (page: Page, name: string) => page.getByRole("navigation", { name: "أقسام الأسئلة" }).getByRole("link", { name });
const search = (page: Page) => page.getByRole("searchbox", { name: "دوّر بالرقم أو بكلمة من السؤال" });
const said = (page: Page) => page.getByTestId("notice");
/** The way on from a closed form, since «سؤال وجواب» is open. */
const BROWSE = "تصفّح سؤال وجواب";

async function expectAccessible(page: Page, label: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

test("the switch opens and closes the form for everybody, with the message of the admins", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  const visitor = await context.newPage();
  await page.goto("/admin/questions");
  await expect(page.getByText("مفيش أسئلة جديدة")).toBeVisible();
  const intake = page.getByRole("switch", { name: "استقبال الأسئلة" });
  await expect(intake).not.toBeChecked();
  await visitor.goto("/ask");
  await expect(visitor.getByTestId("ask-card")).toHaveText(`استقبال الأسئلة متوقف مؤقتًا. تقدر تتصفح الأسئلة اللي اتجاوبت.${BROWSE}`);

  await intake.click();
  await expect(page.getByTestId("question-intake").getByTestId("notice")).toHaveText("استقبال الأسئلة اتفتح.");
  await expect(intake).toBeChecked();
  await visitor.goto("/ask");
  await expect(visitor.getByRole("button", { name: "إرسال السؤال" })).toBeVisible();

  await page.getByRole("textbox", { name: "الرسالة اللي بتظهر لما الاستقبال يتقفل" }).fill("رسالة تجريبية للتجربة");
  await intake.click();
  await expect(page.getByTestId("question-intake").getByTestId("notice")).toHaveText("استقبال الأسئلة اتقفل. اللي وصل فاضل زي ما هو.");
  await visitor.goto("/ask");
  await expect(visitor.getByTestId("ask-card")).toHaveText(`رسالة تجريبية للتجربة${BROWSE}`);

  await page.reload();
  await expect(page.getByRole("textbox", { name: "الرسالة اللي بتظهر لما الاستقبال يتقفل" })).toHaveValue("رسالة تجريبية للتجربة");
  await intake.click();
  await expect(intake).toBeChecked();
});

test("the list says what each question needs, and who waits longest is first", async ({ context }) => {
  const admin = await signedInAdmin();
  const { data } = (await admin.send("GET", "/categories")) as { data: { id: string; name: string }[] };
  const fiqh = data.find(({ name }) => name === "فقه")!.id;
  await askAs("one@example.com", "سؤال تجريبي عن الجمع بين الصلاتين في السفر القصير", { category_id: fiqh });
  await askAs("two@example.com", "سؤال تجريبي عن صيام يوم السبت منفردًا");
  const three = await askAs("three@example.com", "سؤال تجريبي عن الزكاة في المال المدّخر", { category_id: fiqh, name: "سائل تجريبي" });
  const four = await askAs("four@example.com", "سؤال تجريبي عن قيام الليل");
  const five = await askAs("five@example.com", "سؤال تجريبي عن الأذكار بعد الصلاة");
  const [{ id, version }] = (await admin.send("POST", "/questions/search", { q: four.code, category: null, page: 1 })).data;
  const answer = { text: "[نص رد الشيخ]", voice_id: null, item_id: null, item_at_sec: null, visibility: "private" };
  await admin.send("POST", `/questions/${id}/answer`, answer, version);
  await admin.close();
  moveQuestion(four.code, "undelivered");
  moveQuestion(five.code, "drafted");

  const page = await signInWithSeededSession(context, ADMIN);
  await page.goto("/admin/questions");
  await expect(lines(page)).toHaveText([
    /^سؤال تجريبي عن الجمع بين الصلاتين في السفر القصيرفقه · .+ · إيميل$/,
    /^سؤال تجريبي عن صيام يوم السبت منفردًا.+ · إيميل$/,
    /^سؤال تجريبي عن الزكاة في المال المدّخرفقه · .+ · إيميل$/,
  ]);
  await expect(tab(page, "جديد")).toHaveText("جديد3");
  // The name and the address are not in the list, and the address nowhere in the panel (Q6).
  await expect(page.getByText("سائل تجريبي")).toHaveCount(0);
  expect(await page.content()).not.toContain("@example.com");
  await page.getByTestId("admin-menu-button").click();
  await expect(page.getByTestId("admin-menu").getByRole("link", { name: "الأسئلة 3 أسئلة لسه محدش بدأ فيها" })).toBeVisible();
  await page.keyboard.press("Escape");
  // While it closes, the page behind it is still hidden from a screen reader.
  await expect(page.getByTestId("admin-menu")).toHaveCount(0);
  await expectAccessible(page, "the inbox");

  await tab(page, "قيد الإجابة").click();
  await expect(lines(page)).toHaveText([/^سؤال تجريبي عن الأذكار بعد الصلاة/]);
  await tab(page, "تمت الإجابة").click();
  await expect(lines(page)).toHaveText([/^سؤال تجريبي عن قيام الليل.+ · إيميل · الرد ما وصلش$/]);
  await expect(page.getByRole("button", { name: "اختار" })).toHaveCount(0);
  await tab(page, "النشر").click();
  await expect(page.getByText("مفيش ردود مستنية النشر")).toBeVisible();
  await page.getByRole("navigation", { name: "أقسام النشر" }).getByRole("link", { name: "منشورة" }).click();
  await expect(page.getByText("لسه مفيش أسئلة منشورة")).toBeVisible();

  await tab(page, "جديد").click();
  await expect(lines(page)).toHaveCount(3);
  await page.getByRole("combobox", { name: "العلم" }).selectOption({ label: "فقه" });
  await expect(lines(page)).toHaveCount(2);
  await expect(page).toHaveURL(new RegExp(`/admin/questions\\?category=${fiqh}$`));
  await expect(tab(page, "جديد")).toHaveText("جديد2");
  await page.getByRole("combobox", { name: "العلم" }).selectOption({ label: "الكل" });
  await expect(lines(page)).toHaveCount(3);

  // A search goes over all parts, by word or number, and its words are in no address (FR-039).
  const addresses: string[] = [];
  page.on("request", (sent) => addresses.push(decodeURIComponent(sent.url())));
  await search(page).fill("الصلاة");
  await search(page).press("Enter");
  await expect(page.getByRole("status").filter({ hasText: "نتايج البحث" })).toHaveText("نتايج البحث في كل الأقسام: سؤال واحد");
  await expect(lines(page)).toHaveText([/^سؤال تجريبي عن الأذكار بعد الصلاةقيد الإجابة · /]);
  await search(page).fill(three.code);
  await search(page).press("Enter");
  await expect(lines(page)).toHaveText([/^سؤال تجريبي عن الزكاة/]);
  await search(page).fill("three@example.com");
  await search(page).press("Enter");
  await expect(page.getByText("مفيش سؤال بالكلام ده")).toBeVisible();
  expect(addresses.filter((address) => /الصلاة|example\.com|Q-/.test(address))).toEqual([]);
  await expect(page).toHaveURL(/\/admin\/questions$/);
  await page.getByRole("button", { name: "امسح البحث" }).click();
  await expect(lines(page)).toHaveCount(3);
});

test("many are closed at once with one reason, by keyboard too", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await page.goto("/admin/questions");
  await page.getByRole("button", { name: "اختار", exact: true }).click();
  await expect(page.getByRole("button", { name: "قفل", exact: true })).toBeDisabled();
  await page.getByRole("checkbox", { name: "اختار: سؤال تجريبي عن الجمع بين الصلاتين" }).check();
  await page.getByRole("checkbox", { name: "اختار: سؤال تجريبي عن صيام يوم السبت" }).check();
  await page.getByRole("button", { name: "قفل سؤالين" }).focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "تقفل سؤالين من غير رد؟" });
  await expect(dialog.getByRole("button", { name: "قفل", exact: true })).toBeDisabled();
  await expectAccessible(page, "the window of closing");
  await dialog.getByRole("radio", { name: "فيه سؤال زيه اتجاوب عليه" }).focus();
  await page.keyboard.press("ArrowDown");
  await expect(dialog.getByRole("radio", { name: "خارج الأسئلة اللي بنستقبلها هنا" })).toBeChecked();
  await dialog.getByRole("button", { name: "قفل", exact: true }).click();
  await expect(said(page).first()).toHaveText("اتقفل سؤالين.");
  await expect(lines(page)).toHaveText([/^سؤال تجريبي عن الزكاة/]);
  await expect(page.getByRole("heading", { level: 2, name: "سؤال واحد" })).toBeFocused();

  await tab(page, "مغلق").click();
  await expect(lines(page)).toHaveCount(2);
  await expect(lines(page).first()).toContainText("خارج الأسئلة اللي بنستقبلها هنا");
});

test("a question that somebody closed meanwhile keeps the others open too", async ({ context }) => {
  const last = await askAs("six@example.com", "سؤال تجريبي عن السترة في المسجد");
  const page = await signInWithSeededSession(context, ADMIN);
  await page.goto("/admin/questions");
  await page.getByRole("button", { name: "اختار", exact: true }).click();
  for (const box of await page.getByRole("checkbox").all()) await box.check();
  moveQuestion(last.code, "closed");
  await page.getByRole("button", { name: "قفل سؤالين" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("radio", { name: "مش واضح كفاية" }).check();
  await dialog.getByRole("button", { name: "قفل", exact: true }).click();
  await expect(dialog.getByRole("alert")).toHaveText("مينفعش التغيير ده من الحالة الحالية.");
  await dialog.getByRole("button", { name: "إلغاء" }).click();
  await page.reload();
  await expect(lines(page)).toHaveText([/^سؤال تجريبي عن الزكاة/]);
});
