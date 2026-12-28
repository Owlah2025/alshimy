import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import type { HumanCheckPlan } from "../test";
import { signedInAdmin } from "./admin-api";
import { expect, test } from "./test";

/**
 * 006, US1 — a visitor asks the sheikh without an account (Ask artboard; D1 to D5, SC-001). Every test has an address of
 * its own, because one can ask twice a day; together they stay under the twenty of one network.
 */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 } });

const QUESTION = "سؤال تجريبي عن الجمع بين الصلاتين لو السفر قصير";
/** The way on from a closed intake, now that there are answers to read (T055). */
const BROWSE = "تصفّح سؤال وجواب";
const PRIVATE_PAGE = /\/ask\/track\/[\w-]{20,}#left=(\d)$/;

const email = (page: Page) => page.getByRole("textbox", { name: "البريد الإلكتروني" });
const question = (page: Page) => page.getByRole("textbox", { name: "سؤالك" });
const send = (page: Page) => page.getByRole("button", { name: "إرسال السؤال" });
const card = (page: Page) => page.getByTestId("ask-card");
const similar = (page: Page) => page.getByTestId("similar-questions");

async function fill(page: Page, address: string, text = QUESTION) {
  await page.goto("/ask");
  await email(page).fill(address);
  await question(page).fill(text);
}

/** The bodies of all questions that were sent. */
function sentFrom(page: Page): { request_id: string; channel: string }[] {
  const sent: { request_id: string; channel: string }[] = [];
  page.on("request", (request) => {
    if (request.method() === "POST" && request.url().endsWith("/api/v1/questions")) sent.push(request.postDataJSON());
  });
  return sent;
}

async function expectAccessible(page: Page, label: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

test("a question is asked with the keyboard, and only its private page has a trace of it", async ({ page }) => {
  const addresses: string[] = [];
  page.on("request", (request) => addresses.push(request.url()));
  await page.goto("/about");
  await page.goto("/ask");
  await expect(page.getByText("الحد سؤالين في اليوم لكل إيميل. اسمك وإيميلك مش بيظهروا لحد. ممكن ننشر السؤال والرد من غير اسمك")).toBeVisible();
  // Nothing is asked of Cloudflare, and no session begins, before somebody uses the form.
  expect(addresses.filter((address) => /cloudflare|session/.test(address))).toEqual([]);

  await email(page).focus();
  await page.keyboard.type("keyboard@example.com");
  await page.keyboard.press("Tab");
  await page.keyboard.type("سائل تجريبي");
  await page.keyboard.press("Tab");
  await expect(page.getByRole("combobox", { name: "العلم" })).toBeFocused();
  await expect(page.getByRole("combobox").getByRole("option")).toHaveText(["اختر", "عقيدة", "فقه", "تفسير", "حديث", "سيرة", "رقائق"]);
  await page.keyboard.press("Tab");
  await page.keyboard.type(QUESTION);
  await expect(page.getByText(`${Array.from(QUESTION).length} / 1500`)).toBeVisible();
  await expect(similar(page).getByRole("link").first()).toBeVisible();
  await page.keyboard.press("Tab");
  while (!(await page.getByRole("radio", { name: "تليجرام" }).evaluate((radio) => radio === document.activeElement))) await page.keyboard.press("Tab");
  await expect(page.getByRole("radio", { name: "تليجرام" })).toBeChecked();
  await expect(page.getByRole("radio", { name: "تليجرام" })).toHaveAccessibleDescription("هتضغط Start في بوت الشيخ الشيمي بعد الإرسال");
  await page.keyboard.press("ArrowUp");
  await expect(page.getByRole("radio", { name: "البريد الإلكتروني" })).toBeChecked();
  while (!(await send(page).evaluate((button) => button === document.activeElement))) await page.keyboard.press("Tab");
  await page.keyboard.press("Enter");
  await page.waitForURL(PRIVATE_PAGE);
  expect(page.url()).toMatch(/#left=1$/);

  // "Back" does not lead to a form that was sent.
  await page.goBack();
  await expect(page).toHaveURL(/\/about$/);
  for (const address of addresses.map(decodeURIComponent)) expect(address).not.toMatch(/keyboard@|سائل|تجريبي/);
});

test("what is wrong stands under its field, and a mistyped address is put right by a press", async ({ page }) => {
  const sent = sentFrom(page);
  await page.goto("/ask");
  await send(page).click();
  await expect(page.getByText("اكتب إيميلك.")).toBeVisible();
  await expect(page.getByText("اكتب سؤالك في 15 حرف على الأقل.")).toBeVisible();
  await expect(email(page)).toBeFocused();
  await expect(email(page)).toHaveAccessibleDescription("اكتب إيميلك.");
  await expectAccessible(page, "two mistakes");

  await email(page).fill("slip@gmial.com");
  await question(page).fill(`${"س".repeat(1501)}`);
  await page.getByRole("button", { name: "تقصد slip@gmail.com؟" }).click();
  await expect(email(page)).toHaveValue("slip@gmail.com");
  await expect(email(page)).toBeFocused();
  await expect(page.getByRole("button", { name: /تقصد/ })).toHaveCount(0);
  await send(page).click();
  await expect(page.getByText("السؤال طويل. الحد 1500 حرف.")).toBeVisible();
  await expect(question(page)).toBeFocused();
  await expect(page.getByText("اكتب إيميلك.")).toHaveCount(0);
  expect(sent).toEqual([]);

  // The hint does not stop anybody whose address is really that one.
  await email(page).fill("slip@gmail.co");
  await question(page).fill(QUESTION);
  await expect(page.getByRole("button", { name: "تقصد slip@gmail.com؟" })).toBeVisible();
  await send(page).click();
  await page.waitForURL(PRIVATE_PAGE);
});

test("similar questions open beside the form, and without an answer nothing is shown", async ({ page }) => {
  await page.goto("/ask");
  await question(page).fill("سؤال تجر");
  await page.waitForTimeout(800);
  await expect(similar(page).getByRole("link")).toHaveCount(0);

  const asked = page.waitForRequest("**/api/v1/questions/similar");
  await question(page).fill("ينفع أجمع بين الصلاتين في السفر؟");
  expect((await asked).postDataJSON()).toEqual({ text: "ينفع أجمع بين الصلاتين في السفر؟" });
  await expect(page.getByText("أسئلة شبه سؤالك اتجاوب عليها")).toBeVisible();
  const first = similar(page).getByRole("link").first();
  await expect(first).toHaveText("سؤال تجريبي عن الجمع بين الصلاتين في السفر");
  await expect(first).toHaveAttribute("target", "_blank");
  expect(decodeURIComponent((await first.getAttribute("href"))!)).toBe("/qa/1-سؤال-تجريبي-عن-الجمع-بين-الصلاتين-في-السفر");
  await expectAccessible(page, "similar questions");

  await page.route("**/api/v1/questions/similar", (route) => route.abort());
  await question(page).fill("ينفع أقصر الصلاة في السفر القصير؟");
  await expect(similar(page).getByRole("link")).toHaveCount(0);
  await expect(page.getByRole("alert").filter({ hasText: /./ })).toHaveCount(0);
});

test("the third question of the day is refused, and its text stays", async ({ page }) => {
  for (const [address, left] of [["third@gmail.com", 1], ["Th.ird@gmail.com", 0]] as const) {
    await fill(page, address);
    await send(page).click();
    await page.waitForURL(PRIVATE_PAGE);
    expect(page.url().match(PRIVATE_PAGE)?.[1]).toBe(String(left));
  }
  await fill(page, "third+again@gmail.com", `${QUESTION}، مرة تالتة`);
  await send(page).click();
  await expect(card(page)).toContainText("وصلت للحد اليومي (سؤالين)");
  await expect(card(page)).toContainText("تقدر تبعت سؤالك بكرة إن شاء الله.");
  await expect(card(page)).toBeFocused();
  await expect(card(page)).toBeInViewport();
  await expect(question(page)).toHaveValue(`${QUESTION}، مرة تالتة`);
  await expect(email(page)).toHaveValue("third+again@gmail.com");
  await expect(send(page)).toBeEnabled();
  await expectAccessible(page, "the day's limit");
});

test("an answer that was lost on the way does not make a second question", async ({ page }) => {
  const sent = sentFrom(page);
  await fill(page, "lost@example.com");
  let answered = 0;
  await page.route("**/api/v1/questions", async (route) => {
    answered = (await route.fetch()).status();
    await route.abort();
  });
  await send(page).click();
  await expect(page.getByRole("alert").filter({ hasText: "مقدرناش نوصل للسيرفر. اتأكد من النت وحاول تاني." })).toBeVisible();
  expect(answered).toBe(201);
  await expect(question(page)).toHaveValue(QUESTION);

  await page.unroute("**/api/v1/questions");
  const again = page.waitForResponse("**/api/v1/questions");
  await send(page).click();
  expect((await again).status()).toBe(200);
  await page.waitForURL(PRIVATE_PAGE);
  // The second question of the day is still there.
  expect(page.url()).toMatch(/#left=1$/);
  expect(sent.map(({ request_id }) => request_id)).toEqual([sent[0].request_id, sent[0].request_id]);
});

test("whoever does not pass the human check is told so, and keeps the text", async ({ page }) => {
  const sent = sentFrom(page);
  await page.addInitScript((plan: HumanCheckPlan) => {
    window.humanCheckPlan = plan;
  }, { error: "300010" });
  await fill(page, "human@example.com");
  await send(page).click();
  await expect(page.getByRole("alert").filter({ hasText: "مقدرناش نتأكد إنك مش روبوت. جرّب تاني." })).toBeVisible();
  expect(sent).toEqual([]);
  await expect(question(page)).toHaveValue(QUESTION);
  expect(await page.evaluate(() => window.humanChecks?.every((action) => action === "ask"))).toBe(true);
});

test("a link of the site asks before a question is lost", async ({ page }) => {
  await page.goto("/ask");
  const home = page.getByTestId("bottom-nav").getByRole("link", { name: "الرئيسية" });
  const asks = page.getByRole("dialog").filter({ hasText: "سؤالك لسه ما اتبعتش" });
  await question(page).fill("سؤال");
  await home.click();
  await expect(asks).toContainText("لو خرجت دلوقتي، اللي كتبته هيضيع.");
  await expectAccessible(page, "the question before leaving");
  await asks.getByRole("button", { name: "كمّل كتابة" }).click();
  await expect(asks).toBeHidden();
  await expect(question(page)).toHaveValue("سؤال");

  await page.getByTestId("menu-button").click();
  await page.getByTestId("menu-drawer").getByRole("link", { name: "السلاسل العلمية" }).click();
  await asks.getByRole("button", { name: "اخرج" }).click();
  await expect(page).toHaveURL(/\/series$/);

  // An empty form is left without a word.
  await page.goto("/ask");
  await home.click();
  await expect(page).toHaveURL(/\/$/);
});

test("without a bot there is nothing to choose, also when it goes while somebody writes", async ({ page }) => {
  const admin = await signedInAdmin();
  const sent = sentFrom(page);
  try {
    await fill(page, "nobot@example.com");
    await expect(page.getByRole("group", { name: "استلم الرد على" })).toBeVisible();
    await admin.setSettings({ answers_by_telegram: false });
    await send(page).click();
    await expect(page.getByRole("alert").filter({ hasText: "الرد على تليجرام مش متاح دلوقتي." })).toBeVisible();
    await expect(page.getByText("استلم الرد على")).toHaveCount(0);
    await expect(question(page)).toHaveValue(QUESTION);
    await send(page).click();
    await page.waitForURL(PRIVATE_PAGE);
    expect(sent).toMatchObject([{ channel: "telegram" }, { channel: "email" }]);

    await page.goto("/ask");
    await expect(send(page)).toBeVisible();
    await expect(page.getByText("استلم الرد على")).toHaveCount(0);
  } finally {
    await admin.setSettings({ answers_by_telegram: true });
    await admin.close();
  }
});

test("a closed intake says so in place of the form, and to whoever was writing", async ({ page }) => {
  const admin = await signedInAdmin();
  const opened = await admin.setSettings({ question_intro: "[نص الشيخ] <b>كما كتبه</b>" });
  try {
    await fill(page, "closed@example.com");
    // His text, letter by letter.
    await expect(page.getByTestId("ask-intro")).toHaveText("[نص الشيخ] <b>كما كتبه</b>");
    await admin.setSettings({ question_intake_open: false, question_closed_message: "رسالة تجريبية من الأدمن" });
    await send(page).click();
    await expect(card(page)).toHaveText(`رسالة تجريبية من الأدمن${BROWSE}`);
    await expect(card(page).getByRole("link", { name: BROWSE })).toHaveAttribute("href", "/qa");
    await expect(card(page)).toBeFocused();
    await expect(question(page)).toHaveValue(QUESTION);
    await expectAccessible(page, "closed while somebody writes");

    await page.goto("/about");
    await page.goto("/ask");
    await expect(card(page)).toHaveText(`رسالة تجريبية من الأدمن${BROWSE}`);
    await expect(page.getByTestId("ask-form")).toHaveCount(0);
    await expect(page.getByTestId("ask-intro")).toHaveCount(0);
    await expectAccessible(page, "closed");

    await admin.setSettings({ question_closed_message: "" });
    await page.reload();
    await expect(card(page)).toHaveText(`استقبال الأسئلة متوقف مؤقتًا. تقدر تتصفح الأسئلة اللي اتجاوبت.${BROWSE}`);
  } finally {
    await admin.setSettings({ ...opened, question_intake_open: true, question_closed_message: "" });
    await admin.close();
  }
});
