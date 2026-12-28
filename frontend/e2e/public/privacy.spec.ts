import { expectNoViolations, PHONE } from "./exam-room";
import { PUBLIC_PAGES } from "./pages";
import { expect, test } from "./test";

/** US8 of spec 004 — «الخصوصية», and the way to it from the end of every public page (FR-038). US8 of 006 — what it says of questions (FR-040). */

test("the page names what the site keeps, YouTube's rules and the address to write to", async ({ page }) => {
  await page.goto("/privacy");
  const main = page.getByRole("main");
  await expect(main.getByRole("heading", { level: 2 })).toHaveText([
    "المشاهدة والاستماع بدون حساب",
    "ما يبقى على جهازك",
    "لو أنشأت حسابًا",
    "لو دخلت اختبارًا",
    "حذف حسابك",
    "لو سألت الشيخ",
    "الأعداد",
    "سجلات الخادم",
    "يوتيوب وفيسبوك",
    "خدمات نستخدمها",
    "للتواصل",
  ]);
  await expect(main).toContainText("لا يحتاج الاستماع أو المشاهدة أو البحث ولا إرسال سؤال إلى حساب.");
  await expect(main).toContainText("نعدّ مرات تشغيل كل درس دون أن نسجّل من شغّله.");
  // What is kept, how long, also of a question that waits, and in the backups.
  await expect(main).toContainText("نحذف البريد والاسم ومعرّف المحادثة بعد 180 يومًا من الرد أو إغلاق السؤال، ويبقى السؤال والرد بدونها.");
  await expect(main).toContainText("وما دام سؤالك ينتظر الرد فإننا نحتفظ بها، لأن الرد لا يصل إليك بدونها.");
  await expect(main).toContainText("وقد تبقى في النسخ الاحتياطية المشفّرة حتى شهرين بعد الحذف.");
  await expect(main).toContainText("قد ننشر السؤال بعد إعادة صياغته، والرد عليه، دون ما يدل عليك.");
  await expect(main).toContainText("Resend، وهي تحتفظ بنسخة من الرسالة 30 يومًا، والردود على تليجرام عبر Telegram، وتنطبق عليها شروطه.");
  // Of an account and an exam, and how both go (D27 of 007).
  await expect(main).toContainText("نحفظ مكان توقفك والدروس التي سمعتها عندنا أيضًا، لتجدها على أجهزتك الأخرى. وعند تسجيل الخروج نمسحها من الجهاز.");
  await expect(main).toContainText("وكلمة السر مشفّرة بطريقة لا تسمح بقراءتها");
  await expect(main).toContainText("يراها المشرفون على الموقع فقط، ومعها اسمك وبريدك، ليصححوا الأسئلة المقالية.");
  await expect(main).toContainText("من صفحة «حسابي» في أي وقت. نحذف فورًا اسمك وبريدك وما سمعته ومحاولاتك ودرجاتك.");
  await expect(main).toContainText("ويبقى عنوان بريدك مشفّرًا في سجل الرسائل حتى 7 أيام");
  await expect(main).toContainText("والتسجيل الذي لا يكتمل نحذف بياناته خلال 24 ساعة.");
  await expect(main).toContainText("وإن أُضيف بريدك يومًا إلى قائمة المشرفين، يبقى في سجل لوحة التحكم ولا يُحذف.");
  await expect(main).toContainText("YouTube API Services");
  await expect(main.getByRole("link", { name: "شروط خدمة يوتيوب" })).toHaveAttribute("href", "https://www.youtube.com/t/terms");
  await expect(main.getByRole("link", { name: "سياسة خصوصية جوجل" })).toHaveAttribute("href", "https://policies.google.com/privacy");
  // The address of the run's environment (global-setup.ts).
  await expect(main.getByRole("link", { name: "contact@alshimy.test" })).toHaveAttribute("href", "mailto:contact@alshimy.test");
});

test("on a phone the page fits, in both themes", async ({ page }) => {
  await page.setViewportSize(PHONE);
  await page.goto("/privacy");
  await expect(page.getByRole("heading", { name: "حذف حسابك" })).toBeVisible();
  await expectNoViolations(page, "/privacy");
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});

test("the end of every public page leads to it, and no other page has the address", async ({ page }) => {
  test.setTimeout(90_000);
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 844 });
    for (const { path } of PUBLIC_PAGES) {
      await page.goto(path);
      await expect(page.getByTestId("site-footer").getByRole("link", { name: "الخصوصية" }).filter({ visible: true }), path).toHaveCount(1);
      if (path !== "/privacy") expect(await page.content(), path).not.toContain("contact@alshimy.test");
    }
  }
  await page.getByTestId("site-footer").getByRole("link", { name: "الخصوصية" }).filter({ visible: true }).click();
  await expect(page).toHaveURL("/privacy");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("الخصوصية");
});

test("the site map has it", async ({ page }) => {
  expect(await (await page.request.get("/sitemap.xml")).text()).toMatch(/\/privacy<\/loc>/);
});
