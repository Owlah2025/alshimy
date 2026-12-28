import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { faultyServices, fullBoard, QUIET_BOARD, showBoard } from "./boards";
import { signedInAdmin } from "./public/admin-api";
import { SEEDED_SERIES_ID, ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { expect, test } from "./test";

/** 006, US9 — «الرئيسية» of the panel (AdminDashboard artboard; D17 to D19; FR-040 to FR-043). */
test.use({ viewport: { width: 390, height: 844 } });

const BOARD = "**/api/v1/admin/dashboard";
const card = (page: Page, id: string) => page.getByTestId(`board-${id}`);
const service = (page: Page, id: string) => page.getByTestId(`service-${id}`);

async function expectAccessible(page: Page, label: string) {
  for (const width of [390, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    for (const colorScheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme });
      const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
      expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${width}, ${colorScheme}`).toEqual([]);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}, ${width}: too wide`).toBeLessThanOrEqual(0);
  }
}

test("the first page of the panel greets the admin and says what happened last", async ({ context }) => {
  const admin = await signedInAdmin();
  const { title } = (await admin.send("GET", `/series/${SEEDED_SERIES_ID}`)) as { title: string };
  await admin.change("POST", `/series/${SEEDED_SERIES_ID}`, "/state", { state: "hidden" });
  await admin.change("POST", `/series/${SEEDED_SERIES_ID}`, "/state", { state: "published" });
  await admin.close();

  const page = await signInWithSeededSession(context, ADMIN);
  await page.goto("/admin");
  await expect(page).toHaveTitle(/^الرئيسية/);
  const greeting = page.getByRole("heading", { level: 1 });
  await expect(greeting).toHaveText(/^السلام عليكم يا .+/);
  const name = (await greeting.innerText()).replace("السلام عليكم يا ", "");
  for (const heading of ["محتاج منك", "آخر 7 أيام", "آخر النشاط", "حالة الخدمات"]) {
    await expect(page.getByRole("heading", { level: 2, name: heading })).toBeVisible();
  }
  await expect(page.getByTestId("board-services").getByRole("heading", { level: 3 })).toHaveText([
    "مزامنة يوتيوب",
    "الإيميلات",
    "بوت تليجرام",
    "التخزين",
    "تجهيز الفيديو",
    "النسخة الاحتياطية",
  ]);
  const last = page.getByTestId("board-activity").getByRole("listitem").first();
  await expect(last).toHaveText(`${name} نشر «${title}»دلوقتي`);
  await last.getByRole("link").click();
  await expect(page).toHaveURL(new RegExp(`/admin/series/${SEEDED_SERIES_ID}`));
  await expect(page.getByRole("heading", { level: 1 })).toContainText(title);
});

test("a full day: every number leads to where its work is done", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await page.goto("/admin");
  await showBoard(page, fullBoard(new Date()));
  await expect(card(page, "questions")).toHaveText("5أسئلة جديدةأقدم سؤال من يومين");
  await expect(card(page, "publish")).toHaveText("3ردود مستنية النشرمحتاجة حد يراجعها");
  await expect(card(page, "failed")).toHaveText("1ردود ما وصلتشافتح السؤال وشوف السبب");
  await expect(card(page, "grading")).toHaveText("4مقالي مستني تصحيحأقدم محاولة من 3 أيام");
  await expect(card(page, "lessons")).toHaveText("2دروس محتاجة مراجعةفيديو فشل تجهيزه · فيديو اتغيّر على يوتيوب");
  for (const [id, address] of [
    ["questions", "/admin/questions"],
    ["publish", "/admin/questions?tab=to_publish"],
    ["failed", "/admin/questions?tab=answered"],
    ["grading", "/admin/grading"],
    ["lessons", "/admin/series"],
  ]) {
    await expect(card(page, id), id).toHaveAttribute("href", address);
  }
  await expect(page.getByTestId("board-week")).toHaveText("مرات تشغيل الدروس2,340+12% عن الأسبوع اللي فاتحسابات جديدة38+5 عن الأسبوع اللي فاتأسئلة اتجاوبت21من 26 وصلتاختبارات اتسلّمت129 ناجحين");
  await expect(page.getByTestId("board-activity").getByRole("listitem")).toHaveText([
    "سؤال جديدمن 20 دقيقة",
    "درس جديد من يوتيوب: «درس تجريبي من القناة»من ساعة",
    "أدمن تجريبي رد على سؤالمن 3 ساعات",
    "فيديو «درس تجريبي 4» فشل تجهيزهمن يوم",
    "أدمن تجريبي حذف «درس تجريبي مكرر»من يوم",
    "أدمن تجريبي نشر رد في «سؤال وجواب»من يومين",
  ]);
  await expect(page.getByTestId("board-activity").getByRole("link")).toHaveCount(5);
  await expect(page.getByTestId("on-the-site")).toHaveText("مفيش بث دلوقتي · الرئيسية بتعرض «سلسلة تجريبية»");
  await expect(service(page, "email")).toHaveText("الإيميلاتقربت على الحد84 من 100 النهارده");
  await expect(service(page, "video").getByRole("link", { name: "1 فيديو فشل" })).toHaveAttribute("href", "/admin/series/s?lesson=l");
  await expectAccessible(page, "a full day");
});

test("a quiet day has no numbers to look at, and says which services are not connected", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await page.goto("/admin");
  await showBoard(page, QUIET_BOARD);
  await expect(page.getByTestId("board-waiting")).toHaveText("محتاج منكمفيش حاجة مستنياك.");
  await expect(page.getByTestId("board-waiting").getByRole("link")).toHaveCount(0);
  await expect(page.getByTestId("board-week")).toHaveText("مرات تشغيل الدروس0حسابات جديدة0 زي الأسبوع اللي فاتأسئلة اتجاوبت0من 0 وصلتاختبارات اتسلّمت0");
  await expect(page.getByText("لسه مفيش نشاط.")).toBeVisible();
  await expect(page.getByTestId("on-the-site")).toHaveText("مفيش بث دلوقتي");
  for (const id of ["youtube", "email", "telegram", "storage", "backup"]) {
    await expect(service(page, id), id).toHaveAttribute("data-state", "off");
  }
  await expect(service(page, "video")).toHaveText("تجهيز الفيديوشغالمفيش فيديوهات بتتجهز دلوقتي");
  await expectAccessible(page, "a quiet day");
});

/** Each is alone on its board, so no other fault can stand in for it. */
const FAULTS: [keyof ReturnType<typeof faultyServices>, string, string][] = [
  ["youtube", "bad", "مزامنة يوتيوبفيها مشكلةوصلنا للحد اليومي ليوتيوب، فالفحص بقى كل ربع ساعة لحد بكرة."],
  ["email", "bad", "الإيميلاتوصلنا للحد100 من 100 النهارده · 3 ردود هتتبعت بكرة"],
  ["telegram", "bad", "بوت تليجراممش بيردمش بيرد من 12 دقيقة. الردود بتروح بالإيميل."],
  ["storage", "warn", "التخزينمتأخرآخر حساب من 3 أيام · 86 جيجا · حوالي 1.14 دولار الشهر ده · من غير النسخ الاحتياطية"],
  ["video", "bad", "تجهيز الفيديوفيه مشكلة2 فيديو فشل · 4 مستني دوره"],
  ["backup", "bad", "النسخة الاحتياطيةمتأخرةآخر نسخة من 3 أيام"],
];

test("the board that stays open asks every five minutes, and shows each fault", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await page.clock.install();
  await page.goto("/admin");
  await expect(page.getByTestId("board-services")).toBeVisible();
  for (const [id, state, text] of FAULTS) {
    const now = new Date(await page.evaluate(() => Date.now()) + 5 * 60_000);
    const board = { ...QUIET_BOARD, services: { ...QUIET_BOARD.services, [id]: faultyServices(now)[id] } };
    await page.unroute(BOARD);
    await page.route(BOARD, (route) => route.fulfill({ json: board }));
    await page.clock.fastForward("05:00");
    await expect(service(page, id), id).toHaveAttribute("data-state", state);
    await expect(service(page, id), id).toHaveText(text);
  }
  await showBoard(page, { ...QUIET_BOARD, services: faultyServices(new Date(await page.evaluate(() => Date.now()))) });
  await expect(service(page, "youtube")).toHaveAttribute("data-state", "bad");
  await expectAccessible(page, "faults");
});

test("a board that is not seen asks nothing, and one without answers says how old it is", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  let asked = 0;
  await page.route(BOARD, (route) => {
    asked += 1;
    return route.abort();
  });
  await page.clock.install();
  await page.goto("/admin");
  await expect(page.getByText("الأرقام بتتحدّث كل 5 دقايق.")).toBeVisible();
  const see = (state: string) =>
    page.evaluate((seen) => {
      Object.defineProperty(document, "visibilityState", { value: seen, configurable: true });
      document.dispatchEvent(new Event("visibilitychange"));
    }, state);
  await see("hidden");
  await page.clock.fastForward("20:00");
  expect(asked).toBe(0);
  await expect(page.getByText(/^الأرقام دي من 20 دقيقة، ومش عارفين نحدّثها دلوقتي\.$/)).toBeVisible();
  await see("visible");
  await expect.poll(() => asked).toBe(1);

  await showBoard(page, QUIET_BOARD);
  await expect(page.getByText("الأرقام بتتحدّث كل 5 دقايق.")).toBeVisible();
});
