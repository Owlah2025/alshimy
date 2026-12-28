import AxeBuilder from "@axe-core/playwright";
import type { BrowserContext, Page, Request } from "@playwright/test";
import type { NewQuestion } from "../src/lib/api/questions";
import { signedInAdmin } from "./public/admin-api";
import { askAs, moveQuestion } from "./questions";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { expect, test } from "./test";

/** 006, US3 — one question and its answer at the size of a phone (Admin artboard; D13, D15; FR-011 to FR-016). */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 } });

const ANSWER = "[نص رد الشيخ]\nسطر تاني";
const text = (page: Page) => page.getByRole("textbox", { name: "الرد المكتوب" });
const draftState = (page: Page) => page.getByTestId("draft-state");
const send = (page: Page) => page.getByRole("button", { name: "إرسال الرد" });
const said = (page: Page) => page.getByTestId("notice");
const answerOf = (visitor: Page) => visitor.getByTestId("answer");
const menu = async (page: Page, action: string) => {
  await page.getByRole("button", { name: "خيارات السؤال" }).click();
  await page.getByRole("menuitem", { name: action }).click();
};

async function expectAccessible(page: Page, label: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

const codes: string[] = [];

/** A new question, by the number of the asker: a network has twenty a day, and an address two. */
async function asked(who: string, body: string, further: Partial<NewQuestion> = {}) {
  const { code, track } = await askAs(`${who}@example.com`, body, further);
  codes.push(code);
  const admin = await signedInAdmin();
  const [{ id }] = (await admin.send("POST", "/questions/search", { q: code, category: null, page: 1 })).data as { id: string }[];
  await admin.close();
  return { code, id, page: `/admin/questions/${id}`, track: `/ask/track/${track}` };
}

/** The same admin elsewhere: what they write there is another version of the question. */
async function draftElsewhere(id: string, body: string) {
  const admin = await signedInAdmin();
  const { version } = await admin.send("GET", `/questions/${id}`);
  await admin.send("PUT", `/questions/${id}/draft`, { text: body, voice_id: null, item_id: null, item_at_sec: null, visibility: "private" }, version);
  await admin.close();
}

/** What a page sends that changes something. */
function changes(page: Page): string[] {
  const seen: string[] = [];
  page.on("request", (request: Request) => {
    if (request.method() !== "GET" && request.url().includes("/questions/")) seen.push(`${request.method()} ${new URL(request.url()).pathname.split("/").at(-1)}`);
  });
  return seen;
}

async function chooseLesson(page: Page, words: string, title: string) {
  await page.getByRole("button", { name: "اربط بدرس" }).click();
  const picker = page.getByTestId("lesson-picker");
  await picker.getByRole("searchbox", { name: "اسم الدرس أو السلسلة" }).fill(words);
  await picker.getByRole("searchbox", { name: "اسم الدرس أو السلسلة" }).press("Enter");
  await picker.getByRole("button", { name: title }).click();
  await expect(picker).toHaveCount(0);
}

const signIn = (context: BrowserContext) => signInWithSeededSession(context, ADMIN);

let before: Record<string, unknown> = {};
test.beforeAll(async () => {
  const admin = await signedInAdmin();
  before = await admin.setSettings({ question_intake_open: true, question_daily_limit: 2, question_intro: "" });
  await admin.close();
});
// The next spec finds the panel as it was.
test.afterAll(async () => {
  for (const code of codes.splice(0)) moveQuestion(code, "deleted");
  const admin = await signedInAdmin();
  await admin.setSettings(before);
  await admin.close();
});

test("an answer in writing is kept while it is written, goes out once, and the asker reads it", async ({ context }) => {
  const question = await asked("answer-text", "سؤال تجريبي عن المسح على الخفين\nفي السفر", { name: "سائل تجريبي" });
  const page = await signIn(context);
  await page.goto("/admin/questions");
  await page.getByTestId("question-line").filter({ hasText: "المسح على الخفين" }).getByRole("link").click();
  await expect(page.getByRole("heading", { level: 1, name: `السؤال ${question.code}` })).toBeVisible();
  await expect(page).toHaveTitle(/^الأسئلة/);
  await expect(page.getByTestId("question-text")).toHaveText("سؤال تجريبي عن المسح على الخفين\nفي السفر");
  await expect(page.getByText("السائل: سائل تجريبي")).toBeVisible();
  await expect(page.getByText("هيتبعت بالإيميل")).toBeVisible();
  expect(await page.content()).not.toContain("@example.com");
  await expect(page.getByRole("radio", { name: "خاص للسائل" })).toBeChecked();
  await expectAccessible(page, "a new question");

  const sentByPage = changes(page);
  await send(page).click();
  await expect(page.getByText("اكتب الرد أو سجّله أو اربطه بدرس الأول.")).toBeVisible();
  await expect(text(page)).toBeFocused();
  expect(sentByPage).toEqual([]);

  await text(page).fill(ANSWER);
  await expect(draftState(page)).toHaveText("اتحفظ");
  await expect(page.getByTestId("question")).toHaveAttribute("data-status", "in_progress");
  await page.reload();
  await expect(text(page)).toHaveValue(ANSWER);

  await page.getByRole("combobox", { name: "العلم" }).selectOption({ label: "فقه" });
  await expect(said(page)).toHaveText("العلم اتغيّر.");
  sentByPage.length = 0;
  await send(page).dblclick();
  await expect(page.getByTestId("sent")).toHaveText("بيتبعت… الرد خاص ومش هيتنشر.");
  await expect(page.getByTestId("sent")).toBeFocused();
  // Longer than the two seconds of a draft: nothing comes after the answer.
  await page.waitForTimeout(3_000);
  expect(sentByPage).toEqual(["POST answer"]);
  // The page says by itself that the answer is out.
  await expect(page.getByTestId("sent")).toHaveText("اتبعت الرد بالإيميل. الرد خاص ومش هيتنشر.");
  await expect(page.getByTestId("deliveries").getByRole("listitem")).toHaveText(/^اتبعت بالإيميل · /);
  await expect(page.getByTestId("answer-view")).toHaveText(ANSWER);
  await expectAccessible(page, "a question that was answered");

  const visitor = await context.newPage();
  await visitor.goto(question.track);
  await expect(answerOf(visitor)).toContainText(ANSWER);
});

test("a lesson alone is an answer, and with a text both are there", async ({ context }) => {
  const alone = await asked("answer-lesson", "سؤال تجريبي عن أواني الذهب");
  const both = await asked("answer-both", "سؤال تجريبي عن أقسام المياه");
  const page = await signIn(context);
  await page.goto(alone.page);
  await page.getByRole("button", { name: "اربط بدرس" }).click();
  await page.getByTestId("lesson-picker").getByRole("searchbox").fill("كلام مش موجود");
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("lesson-picker").getByRole("status")).toHaveText("مفيش درس بالاسم ده");
  await expectAccessible(page, "the lesson picker");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "اربط بدرس" })).toBeFocused();
  await chooseLesson(page, "الآنية", "باب الآنية");
  const minute = page.getByRole("textbox", { name: "من الدقيقة" });
  await minute.fill("99:00:00");
  await minute.blur();
  await expect(page.getByTestId("linked-lesson")).toContainText("اكتبها زي 12:40، ومتعدّيش آخر الدرس.");
  await send(page).click();
  await expect(minute).toBeFocused();
  await minute.fill("12:40");
  await page.getByRole("radio", { name: "قابل للنشر" }).check();
  await expect(draftState(page)).toHaveText("اتحفظ");
  await expectAccessible(page, "an answer with a lesson");
  await send(page).click();
  await expect(page.getByTestId("sent")).toHaveText("بيتبعت… السؤال دخل قائمة النشر، وأي أدمن يقدر يراجع صياغته وينشره.");
  // Its asker is known, so their name is looked for before it is published.
  await expect(page.getByTestId("publish-form")).toBeVisible();
  await expect(page.getByTestId("name-gone")).toHaveCount(0);
  const visitor = await context.newPage();
  await visitor.goto(alone.track);
  await expect(answerOf(visitor)).toContainText("باب الآنية");
  await expect(answerOf(visitor)).toContainText("12:40");

  // The way to the question that waits the longest.
  await page.getByRole("link", { name: "السؤال اللي بعده" }).click();
  await expect(page.getByRole("heading", { level: 1, name: `السؤال ${both.code}` })).toBeVisible();
  await text(page).fill(ANSWER);
  await chooseLesson(page, "أقسام المياه", "كتاب الطهارة: أقسام المياه");
  await send(page).click();
  await expect(page.getByTestId("sent")).toBeVisible();
  await expect(page.getByText("مفيش أسئلة جديدة تانية.")).toBeVisible();
  await visitor.goto(both.track);
  await expect(answerOf(visitor)).toContainText(ANSWER);
  await expect(answerOf(visitor)).toContainText("كتاب الطهارة: أقسام المياه");
});

test("two admins: who began is named, and nobody's words are lost", async ({ context }) => {
  const question = await asked("two-admins", "سؤال تجريبي عن صلاة الجماعة");
  moveQuestion(question.code, "begun");
  const page = await signIn(context);
  await page.goto(question.page);
  await expect(page.getByTestId("other-admin")).toHaveText(/^المشرف الأول بدأ يرد .+\.$/);
  await expect(text(page)).toHaveValue("[مسودة المشرف الأول]");

  await draftElsewhere(question.id, "[نص من مكان تاني]");
  const sentByPage = changes(page);
  await text(page).fill("[نص مكتوب هنا]");
  const conflict = page.getByTestId("conflict");
  await expect(conflict).toContainText("مشرف تاني عدّل الرد ده أو بعته.");
  await expect(text(page)).toHaveValue("[نص مكتوب هنا]");
  await expect(send(page)).toBeDisabled();
  await conflict.getByRole("button", { name: "شوف اللي عنده" }).click();
  await expect(conflict.getByRole("region", { name: "اللي عنده" })).toHaveText("[نص من مكان تاني]");
  await expectAccessible(page, "two versions");
  // Nothing goes over the other's words by itself.
  await page.waitForTimeout(2_500);
  expect(sentByPage).toEqual(["PUT draft"]);
  await conflict.getByRole("button", { name: "كمّل باللي كتبته" }).click();
  await expect(conflict).toHaveCount(0);
  await expect(draftState(page)).toHaveText("اتحفظ");
  await page.reload();
  await expect(text(page)).toHaveValue("[نص مكتوب هنا]");

  await draftElsewhere(question.id, "[نص تاني من مكان تاني]");
  await text(page).fill("[نص هيترمي]");
  await conflict.getByRole("button", { name: "شوف اللي عنده" }).click();
  await conflict.getByRole("button", { name: "سيب اللي كتبته وخد اللي عنده" }).click();
  await expect(text(page)).toHaveValue("[نص تاني من مكان تاني]");

  // The other one sent an answer: no second answer can take its place.
  const admin = await signedInAdmin();
  const { version } = await admin.send("GET", `/questions/${question.id}`);
  const theirs = { text: "[رد المشرف التاني]", voice_id: null, item_id: null, item_at_sec: null, visibility: "private" };
  await admin.send("POST", `/questions/${question.id}/answer`, theirs, version);
  await admin.close();
  await text(page).fill("[رد متأخر]");
  await conflict.getByRole("button", { name: "شوف اللي عنده" }).click();
  await expect(conflict.getByRole("button", { name: "كمّل باللي كتبته" })).toHaveCount(0);
  await conflict.getByRole("button", { name: "سيب اللي كتبته وخد اللي عنده" }).click();
  await expect(page.getByTestId("answer-view")).toHaveText("[رد المشرف التاني]");
});

test("a page that is left or closed in the middle keeps the draft, and a draft can be thrown away", async ({ context }) => {
  const question = await asked("closed-page", "سؤال تجريبي عن سجود السهو");
  const page = await signIn(context);
  await page.goto(question.page);
  // Before the two seconds are over.
  await text(page).fill("[نص قبل ما الصفحة تتساب]");
  await page.getByRole("link", { name: "الأسئلة", exact: true }).first().click();
  await expect(page).toHaveURL(/\/admin\/questions$/);
  await page.goto(question.page);
  await expect(text(page)).toHaveValue("[نص قبل ما الصفحة تتساب]");

  await text(page).fill("[نص اتحفظ]");
  await expect(draftState(page)).toHaveText("اتحفظ");
  // It failed on CI. A page that closes tells Playwright of its last request only sometimes, so nothing seen is no proof that nothing was sent.
  const last: string[] = [];
  const isDraft = (request: Request) => request.method() === "PUT" && request.url().endsWith("/draft");
  context.on("request", (request) => isDraft(request) && last.push("sent"));
  context.on("response", (response) => isDraft(response.request()) && last.push(String(response.status())));
  context.on("requestfailed", (request) => isDraft(request) && last.push(request.failure()?.errorText ?? "failed"));
  await text(page).fill("[نص قبل ما الصفحة تتقفل]");
  await page.close({ runBeforeUnload: true });
  const again = await context.newPage();
  await expect(async () => {
    await again.goto(question.page);
    await expect(text(again), `the draft of the closed page: ${last.join(", ") || "no request seen"}`).toHaveValue("[نص قبل ما الصفحة تتقفل]", { timeout: 1_000 });
  }).toPass({ timeout: 15_000 });

  await menu(again, "امسح المسودة");
  await again.getByTestId("discard-draft").getByRole("button", { name: "امسح" }).click();
  await expect(said(again)).toHaveText("المسودة اتمسحت.");
  await expect(again.getByTestId("question")).toHaveAttribute("data-status", "received");
  await again.reload();
  await expect(text(again)).toHaveValue("");

  await menu(again, "قفل من غير رد");
  const closing = again.getByRole("dialog");
  await closing.getByRole("radio", { name: "مش واضح كفاية" }).check();
  await closing.getByRole("button", { name: "قفل", exact: true }).click();
  await expect(again.getByText("اتقفل من غير رد: مش واضح كفاية.")).toBeVisible();
  await expect(text(again)).toHaveCount(0);
  await expectAccessible(again, "a closed question");
  await again.getByRole("button", { name: "افتحه تاني" }).click();
  await expect(said(again)).toHaveText("السؤال رجع «جديد».");
  await expect(text(again)).toBeVisible();
});

let corrected: Awaited<ReturnType<typeof asked>>;

test("a sent answer changes only by «عدّل», and asks before a correction is lost", async ({ context }) => {
  const question = (corrected = await asked("corrected", "سؤال تجريبي عن قضاء الصيام"));
  const page = await signIn(context);
  await page.goto(question.page);
  await text(page).fill("[الرد القديم]");
  await send(page).click();
  await expect(page.getByTestId("sent")).toBeVisible();
  const visitor = await context.newPage();
  await visitor.goto(question.track);
  await expect(answerOf(visitor)).toContainText("[الرد القديم]");

  await page.goto(question.page);
  await expect(page.getByTestId("sent")).toHaveCount(0);
  await page.getByRole("button", { name: "تعديل الرد" }).click();
  await expect(page.getByText("الرد اتبعت خاص، فمينفعش يتنشر.")).toBeVisible();
  await expect(page.getByRole("radio", { name: "قابل للنشر" })).toBeDisabled();
  const sentByPage = changes(page);
  await text(page).fill("[الرد الجديد]");
  await expectAccessible(page, "a correction");
  // For longer than a draft waits, nothing leaves the page and the asker has the old text.
  await page.waitForTimeout(3_500);
  expect(sentByPage).toEqual([]);
  await visitor.reload();
  await expect(answerOf(visitor)).toContainText("[الرد القديم]");

  await page.getByRole("link", { name: "الأسئلة", exact: true }).first().click();
  const leaving = page.getByRole("dialog", { name: "تسيب التعديل؟" });
  await leaving.getByRole("button", { name: "كمّل الكتابة" }).click();
  await expect(text(page)).toHaveValue("[الرد الجديد]");
  await page.getByRole("button", { name: "إلغاء" }).click();
  await page.getByTestId("leave-correction").getByRole("button", { name: "كمّل الكتابة" }).click();

  await page.getByRole("checkbox", { name: "ابعته تاني للسائل" }).check();
  await page.getByRole("button", { name: "عدّل", exact: true }).click();
  await expect(said(page)).toHaveText("الرد اتعدّل وبيتبعت تاني للسائل.");
  await expect(page.getByTestId("answer-view")).toHaveText("[الرد الجديد]");
  await expect(page.getByRole("button", { name: "تعديل الرد" })).toBeFocused();
  expect(sentByPage).toEqual(["PATCH answer"]);
  await visitor.reload();
  await expect(answerOf(visitor)).toContainText("[الرد الجديد]");

  moveQuestion(question.code, "undelivered");
  await page.reload();
  await expect(page.getByTestId("deliveries")).toContainText("الرد ما وصلش. الإيميل ده مش بيستقبل.");
  await page.getByRole("button", { name: "ابعته تاني" }).click();
  await expect(said(page)).toHaveText("بيتبعت تاني.");
  const newest = page.getByTestId("deliveries").getByRole("listitem").first();
  await expect(newest).toHaveText("بيتبعت…");
  await expect(newest).toHaveText(/^اتبعت بالإيميل · /);
});

test("a question is deleted for ever, and then its link opens nothing", async ({ context }) => {
  const page = await signIn(context);
  await page.goto(corrected.page);
  await menu(page, "امسح السؤال نهائيًا");
  const asking = page.getByTestId("delete-question");
  await expect(asking).toContainText("السؤال والرد والتسجيل وبيانات السائل هيتمسحوا، ورابط المتابعة هيقف. مفيش رجوع.");
  await expectAccessible(page, "the window before deleting");
  await asking.getByRole("button", { name: "إلغاء" }).click();
  await expect(page.getByRole("button", { name: "خيارات السؤال" })).toBeFocused();

  // Another admin changed it meanwhile: the window says so, and nothing goes.
  const admin = await signedInAdmin();
  const [{ id: category }] = (await admin.send("GET", "/categories")).data as { id: string }[];
  const { version } = await admin.send("GET", `/questions/${corrected.id}`);
  await admin.send("PUT", `/questions/${corrected.id}/category`, { category_id: category }, version);
  await admin.close();
  await menu(page, "امسح السؤال نهائيًا");
  await asking.getByRole("button", { name: "امسح نهائيًا" }).click();
  await expect(asking.getByRole("alert")).toHaveText("اتعدّل من حد تاني؛ حدّث الصفحة");
  await page.reload();
  await menu(page, "امسح السؤال نهائيًا");
  await asking.getByRole("button", { name: "امسح نهائيًا" }).click();
  await expect(page.getByTestId("deleted")).toHaveText("السؤال اتمسح نهائيًا.");
  // Nothing is left of it for the end of this file.
  codes.splice(codes.indexOf(corrected.code), 1);
  await expect(page.getByTestId("deleted")).toBeFocused();
  await expectAccessible(page, "after deleting");

  const visitor = await context.newPage();
  await visitor.goto(corrected.track);
  await expect(visitor.getByText("مفيش سؤال بالرابط ده.")).toBeVisible();
});

test("the tab «الأسئلة» of the settings says how many a day, and holds the sheikh's introduction", async ({ context }) => {
  const page = await signIn(context);
  await page.goto("/admin/settings?tab=questions");
  await expect(page.getByRole("switch", { name: "استقبال الأسئلة" })).toBeChecked();
  await expect(page.getByTestId("daily-limit")).toHaveText("2");
  await page.getByRole("button", { name: "أقل" }).click();
  await expect(page.getByRole("button", { name: "أقل" })).toBeDisabled();
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("daily-limit")).toHaveText("1");
  await page.getByRole("button", { name: "أكتر" }).click();
  await page.getByRole("button", { name: "أكتر" }).click();
  await expect(page.getByTestId("daily-limit")).toHaveText("3");
  await page.getByRole("textbox", { name: "المقدمة اللي بتظهر فوق الفورم" }).fill("[مقدمة تجريبية]");
  await page.getByRole("link", { name: "عام" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "إلغاء" }).click();
  await page.getByRole("button", { name: "حفظ التغييرات" }).click();
  await expect(said(page)).toHaveText("اتحفظت التغييرات.");

  const visitor = await context.newPage();
  await visitor.goto("/ask");
  await expect(visitor.getByText("[مقدمة تجريبية]")).toBeVisible();
  await page.reload();
  await expect(page.getByTestId("daily-limit")).toHaveText("3");
});

test("the settings offer the bot only while there is one, and without it visitors are not offered it", async ({ context }) => {
  const page = await signIn(context);
  await page.goto("/admin/settings?tab=questions");
  const box = page.getByRole("checkbox", { name: "بوت تليجرام" });
  const save = page.getByRole("button", { name: "حفظ التغييرات" });
  await expect(page.getByRole("checkbox", { name: "الإيميل (دايمًا متاح)" })).toBeDisabled();
  await expect(box).toBeChecked();
  await expect(box).toHaveAccessibleDescription("متوصل · بيبعت الردود للي ضغط Start");
  await expectAccessible(page, "the settings of the questions");

  const visitor = await context.newPage();
  await visitor.goto("/ask");
  await expect(visitor.getByRole("radio", { name: "تليجرام" })).toBeVisible();
  await box.uncheck();
  await save.click();
  await expect(said(page)).toHaveText("اتحفظت التغييرات.");
  await visitor.reload();
  await expect(visitor.getByRole("textbox", { name: "سؤالك" })).toBeVisible();
  await expect(visitor.getByRole("radio", { name: "تليجرام" })).toHaveCount(0);

  // What the site answers while its bot is silent, and after its token was taken away.
  let bot: { works: boolean } | null = { works: false };
  await page.route("**/api/v1/admin/site-settings", async (route) => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...(await response.json()), telegram_bot: bot } });
  });
  await box.check();
  await save.click();
  await expect(box).toHaveAccessibleDescription("البوت مش بيرد دلوقتي. الرد اللي ميوصلش عليه بيروح بالإيميل.");
  await expect(box).toBeChecked();
  bot = null;
  await page.getByRole("button", { name: "أكتر" }).click();
  const sent = page.waitForRequest((request) => request.method() === "PUT");
  await save.click();
  await expect(box).toHaveAccessibleDescription("البوت لسه مش متوصل.");
  await expect(box).toBeDisabled();
  await expect(box).not.toBeChecked();
  expect((await sent).postDataJSON()).toMatchObject({ answers_by_telegram: true });
});
