import { randomUUID } from "crypto";
import type { Page } from "@playwright/test";
import { messageCountFor, waitForMessageMatching } from "./mailpit";
import { signedInAdmin } from "./public/admin-api";
import { moveQuestion } from "./questions";
import { hear, INVENTED_MICROPHONE, ready, signInToRecord, speak, stop } from "./recorder";
import { expect, test } from "./test";

/**
 * 006, the journey of the constitution (VII): a visitor asks, the sheikh answers, and the answer reaches the asker, who opens
 * it from the message. Nothing is skipped or put into the database, except the failure of a sending.
 */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 }, launchOptions: { args: INVENTED_MICROPHONE } });

const QUESTION = "سؤال تجريبي عن الوضوء بمياه البحر";
const ANSWER = "[نص رد الشيخ]\nسطر تاني";
const LESSON = "باب الآنية";

const deliveries = (page: Page) => page.getByTestId("deliveries").getByRole("listitem");

/** The address of the asker's page, as the message has it. */
function privateLink({ Text }: { Text: string }): string {
  const link = /https?:\/\/\S+\/ask\/track\/[\w-]{43}(?!\S)/.exec(Text)?.[0];
  if (!link) throw new Error("The message has no private link");
  return link;
}

const codes: string[] = [];
let before: Record<string, unknown> = {};
test.beforeAll(async () => {
  const admin = await signedInAdmin();
  before = await admin.setSettings({ question_intake_open: true, question_daily_limit: 2 });
  await admin.close();
});
test.afterAll(async () => {
  for (const code of codes.splice(0)) moveQuestion(code, "deleted");
  const admin = await signedInAdmin();
  await admin.setSettings(before);
  await admin.close();
});

/** Asks through the form, and gives the number of the question. The page is then the private one. */
async function ask(page: Page, address: string, body: string, name: string): Promise<string> {
  await page.goto("/ask");
  await page.getByRole("textbox", { name: "البريد الإلكتروني" }).fill(address);
  await page.getByRole("textbox", { name: "الاسم" }).fill(name);
  await page.getByRole("textbox", { name: "سؤالك" }).fill(body);
  await page.getByRole("button", { name: "إرسال السؤال" }).click();
  await page.waitForURL(/\/ask\/track\/[\w-]{43}/);
  const number = page.getByText(/^Q-[0-9A-Z]{5}$/).first();
  await expect(number).toBeVisible();
  const code = await number.innerText();
  codes.push(code);
  return code;
}

const address = `journey-${randomUUID().slice(0, 8)}@example.com`;
let code = "";
let answered = "";

test("a question is answered with a text, a recording and a lesson, and one email brings its asker to all of it", async ({ browser, context, page: visitor }) => {
  test.setTimeout(120_000);
  code = await ask(visitor, address, QUESTION, "سائل تجريبي");

  const page = await signInToRecord(context);
  await page.goto("/admin/questions");
  await page.getByTestId("question-line").filter({ hasText: QUESTION }).getByRole("link").click();
  await page.getByRole("textbox", { name: "الرد المكتوب" }).fill(ANSWER);
  await speak(page, 2);
  await stop(page).click();
  await expect(ready(page)).toBeVisible();
  await page.getByRole("button", { name: "اربط بدرس" }).click();
  const picker = page.getByTestId("lesson-picker");
  await picker.getByRole("searchbox").fill("الآنية");
  await picker.getByRole("searchbox").press("Enter");
  await picker.getByRole("button", { name: LESSON }).click();
  await page.getByRole("textbox", { name: "من الدقيقة" }).fill("12:40");
  await page.getByRole("button", { name: "إرسال الرد" }).click();
  await expect(page.getByTestId("sent")).toHaveText("اتبعت الرد بالإيميل. الرد خاص ومش هيتنشر.");
  await expect(deliveries(page)).toHaveText([/^اتبعت بالإيميل · /]);
  answered = page.url();

  const email = await waitForMessageMatching(address, ({ Subject }) => Subject === `وصل الرد على سؤالك ${code}`);
  for (const [kind, content] of [["text", email.Text], ["page", email.HTML]] as const) {
    expect(content, kind).toContain("[نص رد الشيخ]");
    expect(content, kind).toContain("فيه كمان رد صوتي (0:0");
    expect(content, kind).toContain(LESSON);
    for (const secret of [QUESTION, "مياه البحر", "سائل تجريبي", address, ".ogg", ".m4a", ".mp3", "/voice"]) expect(content, kind).not.toContain(secret);
  }

  // As from the inbox: a browser that knows nothing of the site.
  const elsewhere = await browser.newContext({ viewport: { width: 390, height: 844 } });
  const reader = await elsewhere.newPage();
  await reader.goto(privateLink(email));
  await expect(reader.getByTestId("answer")).toContainText(ANSWER);
  await expect(reader.getByTestId("answer")).toContainText(LESSON);
  await hear(reader);
  await elsewhere.close();

  // One email, also long after it: the courier looks every two seconds.
  await visitor.waitForTimeout(5_000);
  expect(await messageCountFor(address)).toBe(1);
});

test("an answer that did not arrive says so, and goes out again by a press", async ({ context }) => {
  moveQuestion(code, "undelivered");
  const page = await signInToRecord(context);
  await page.goto(answered);
  await expect(deliveries(page)).toHaveText(["الرد ما وصلش. الإيميل ده مش بيستقبل."]);
  await page.getByRole("button", { name: "ابعته تاني" }).click();
  await expect(page.getByTestId("notice")).toHaveText("بيتبعت تاني.");
  await expect(deliveries(page)).toHaveText([/^اتبعت بالإيميل · /, "الرد ما وصلش. الإيميل ده مش بيستقبل."]);
  await expect(page.getByRole("button", { name: "ابعته تاني" })).toBeVisible();
  expect(await messageCountFor(address)).toBe(2);
});
