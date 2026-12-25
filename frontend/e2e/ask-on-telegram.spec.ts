import { randomInt, randomUUID } from "crypto";
import type { BrowserContext, Page } from "@playwright/test";
import { messageCountFor, waitForMessageMatching } from "./mailpit";
import { signedInAdmin } from "./public/admin-api";
import { askAs, askOnPage, moveQuestion } from "./questions";
import { INVENTED_MICROPHONE, ready, signInToRecord, speak, stop } from "./recorder";
import { BOT_NAME, telegram } from "./telegram";
import { expect, test } from "./test";

/**
 * 006, US6 — the second half of the journey: the answer comes to the chat in which Start was pressed, and by email when
 * there is no such chat or it is gone (FR-023, FR-024, FR-030; SC-005). Telegram is the one in memory.
 */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 }, launchOptions: { args: INVENTED_MICROPHONE } });

const ANSWER = "[نص رد الشيخ]";
const codes: string[] = [];
const someone = () => `telegram-${randomUUID().slice(0, 8)}@example.com`;
/** A person at Telegram, whom no other run knows. */
const chat = () => randomInt(1_000_000, 2_000_000_000);

const connect = (page: Page) => page.getByRole("link", { name: "اربط تليجرام" });
const deliveries = (page: Page) => page.getByTestId("deliveries").getByRole("listitem");

let before: Record<string, unknown> = {};
test.beforeAll(async () => {
  const admin = await signedInAdmin();
  before = await admin.setSettings({ question_intake_open: true, question_daily_limit: 2, answers_by_telegram: true });
  await admin.close();
});
test.afterAll(async () => {
  for (const code of codes.splice(0)) moveQuestion(code, "deleted");
  const admin = await signedInAdmin();
  await admin.setSettings(before);
  await admin.close();
});

/** What the button of the page would give the bot. */
async function wordOf(page: Page): Promise<string> {
  const address = new URL((await connect(page).getAttribute("href")) ?? "");
  expect(`${address.origin}${address.pathname}`).toBe(`https://t.me/${BOT_NAME}`);
  return address.searchParams.get("start") ?? "";
}

/** Opens a question from the inbox, writes the answer, says more, and sends it. */
async function answer(context: BrowserContext, question: string, more?: (page: Page) => Promise<void>): Promise<Page> {
  const page = await signInToRecord(context);
  await page.goto("/admin/questions");
  await page.getByTestId("question-line").filter({ hasText: question }).getByRole("link").click();
  await page.getByRole("textbox", { name: "الرد المكتوب" }).fill(ANSWER);
  await more?.(page);
  await page.getByRole("button", { name: "إرسال الرد" }).click();
  return page;
}

test("the open page notices that Start was pressed, and the answer comes to the chat as a text and a recording", async ({ context, page: visitor }) => {
  test.setTimeout(120_000);
  const [address, person] = [someone(), chat()];
  const code = await askOnPage(visitor, { email: address, name: "سائل تجريبي", body: "سؤال تجريبي عن المسح على الخفين", byTelegram: true });
  codes.push(code);
  await expect(visitor.getByText("اضغط Start في البوت عشان يوصلك الرد")).toBeVisible();

  // Telegram itself is another program: here a page stands in its place.
  await context.route("https://t.me/**", (route) => route.fulfill({ contentType: "text/html", body: "<title>Telegram</title>" }));
  const word = await wordOf(visitor);
  const [opened] = await Promise.all([visitor.waitForEvent("popup"), connect(visitor).click()]);
  expect(new URL(opened.url()).searchParams.get("start")).toBe(word);
  await opened.close();
  await telegram({ do: "press_start", chat: person, payload: word });
  // Nobody touches the page: it asks by itself.
  await expect(visitor.getByRole("status").filter({ hasText: /^تم الربط مع بوت .+\. الرد هيوصلك هناك\.$/ })).toBeVisible({ timeout: 15_000 });
  await expect(connect(visitor)).toHaveCount(0);

  const page = await answer(context, "المسح على الخفين", async (panel) => {
    await speak(panel, 2);
    await stop(panel).click();
    await expect(ready(panel)).toBeVisible();
  });
  await expect(page.getByTestId("sent")).toHaveText("اتبعت الرد على تليجرام. الرد خاص ومش هيتنشر.");
  await expect(deliveries(page)).toHaveText([/^اتبعت على تليجرام · /]);

  const [connected, text, voice, ...further] = await telegram({ do: "messages", chat: person });
  expect(connected).toMatchObject({ kind: "text", text: "تم الربط ✅ هيوصلك الرد هنا إن شاء الله", from_webhook: true });
  expect(text).toMatchObject({ kind: "text", text: `الرد على سؤالك ${code}\n\n${ANSWER}` });
  expect(voice).toMatchObject({ kind: "voice", duration_sec: expect.any(Number) });
  expect(voice.text).toContain(code);
  expect(further).toEqual([]);
  for (const message of [connected, text, voice]) expect(JSON.stringify(message)).not.toMatch(/الخفين|سائل تجريبي|@example/);
  expect(await messageCountFor(address), "not by email as well").toBe(0);
  await visitor.reload();
  await expect(visitor.getByTestId("answer")).toContainText(ANSWER);
});

test("an answer goes by email when Start was never pressed", async ({ context }) => {
  const address = someone();
  const { code } = await askAs(address, "سؤال تجريبي عن سجود السهو", { channel: "telegram" });
  codes.push(code);
  const page = await answer(context, "سجود السهو");
  await expect(page.getByTestId("sent")).toHaveText("اتبعت الرد بالإيميل. الرد خاص ومش هيتنشر.");
  await waitForMessageMatching(address, ({ Subject }) => Subject === `وصل الرد على سؤالك ${code}`);
});

test("an answer goes by email when the asker blocked the bot, and the panel says why", async ({ context, page: visitor }) => {
  const [address, person] = [someone(), chat()];
  const { code, track } = await askAs(address, "سؤال تجريبي عن قضاء الفوائت", { channel: "telegram" });
  codes.push(code);
  await visitor.goto(`/ask/track/${track}`);
  await telegram({ do: "press_start", chat: person, payload: await wordOf(visitor) });
  await telegram({ do: "block", chat: person });

  const page = await answer(context, "قضاء الفوائت");
  await expect(deliveries(page)).toHaveText([/^اتبعت بالإيميل · /, "السائل قفل البوت. اتبعت بالإيميل."]);
  await waitForMessageMatching(address, ({ Subject }) => Subject === `وصل الرد على سؤالك ${code}`);
  expect(await telegram({ do: "messages", chat: person }), "only the word of the connection").toHaveLength(1);
});
