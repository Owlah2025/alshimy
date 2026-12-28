import { randomInt } from "node:crypto";
import type { Page } from "@playwright/test";
import type { WholeAttempt } from "../../src/lib/api/admin-attempts";
import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import { strings } from "../../src/lib/strings";
import { examinee } from "../session/principals";
import { BOT_NAME, telegram } from "../telegram";
import { signedInAdmin } from "./admin-api";
import { expectNoViolations, phoneOf, requestsOf } from "./exam-room";
import { NAWAWI } from "./pages";
import { expect, test } from "./test";

/**
 * US9 of 007 — a released result comes to the chat in which its student pressed Start (FR-011, FR-041; SC-009). Telegram is the
 * one in memory, and nothing of it goes by email.
 */

const words = strings.account.telegram;
const STUDENT = examinee(4);
/** The worker looks every five seconds. */
const ARRIVES = { timeout: 30_000 };
/** The page asks every five seconds. */
const SEEN = { timeout: 15_000 };

const line = (page: Page) => page.getByTestId("account-telegram");
const said = (page: Page) => line(page).getByRole("status");
/** A person at Telegram, whom no other run knows. */
const someone = () => randomInt(1_000_000, 2_000_000_000);
const written = async (chat: number) => (await telegram({ do: "messages", chat })).filter((message) => !message.from_webhook);

/** Presses «اربط تليجرام»: the word that the bot is opened with. */
async function connect(page: Page): Promise<string> {
  const opened = page.context().waitForEvent("page");
  await line(page).getByRole("button", { name: words.link }).click();
  const bot = await opened;
  await bot.waitForURL(`https://t.me/${BOT_NAME}?start=me_*`);
  const word = new URL(bot.url()).searchParams.get("start")!;
  await bot.close();
  await expect(said(page)).toHaveText(new RegExp(`^${words.press} بوت `));
  await expect(said(page).getByRole("link")).toHaveAttribute("href", `https://t.me/${BOT_NAME}?start=${word}`);
  return word;
}

test("connected, a result arrives with its button; blocked, connected again, and disconnected", async ({ browser }) => {
  test.setTimeout(150_000);
  const page = await phoneOf(browser, STUDENT);
  // Nobody asks the real Telegram.
  await page.context().route("https://t.me/**", (route) => route.fulfill({ contentType: "text/html", body: "<title>bot</title>" }));
  const admin = await signedInAdmin();
  const api = await requestsOf(STUDENT);
  const [first, second] = [someone(), someone()];

  await test.step("the student connects", async () => {
    await expect(said(page)).toHaveText(words.unlinked);
    await expectNoViolations(page, "not connected");
    const old = await connect(page);
    // A new link ends the old one.
    const word = await connect(page);
    await telegram({ do: "press_start", chat: second, payload: old });
    await expect(said(page)).toHaveText(new RegExp(`^${words.press}`));
    await telegram({ do: "press_start", chat: first, payload: word });
    await expect(said(page)).toHaveText(words.linked, SEEN);
    await expect(line(page).getByRole("button", { name: words.unlink })).toBeVisible();
    await expectNoViolations(page, "connected");
    // Used once, it is nobody's any more.
    await telegram({ do: "press_start", chat: second, payload: word });
    const [yes] = await telegram({ do: "messages", chat: first });
    const refused = await telegram({ do: "messages", chat: second });
    expect(yes.text).toBe("تم الربط ✅ نتايج اختباراتك هتوصلك هنا");
    expect(refused.map(({ text }) => text)).toEqual(Array(2).fill("الرابط ده مش شغال. افتح حسابي ودوس «اربط تليجرام» تاني."));
    await page.reload();
    await expect(said(page)).toHaveText(words.linked);
  });

  const id = await api.begin(NAWAWI.slug);
  await api.submit(id, 4);
  const attempt = `/attempts/${id}`;
  const give = async (points: number) => {
    let whole = (await admin.send("GET", attempt)) as WholeAttempt;
    for (const { question } of whole.questions.filter((one) => one.question.kind === "essay")) {
      whole = (await admin.send("PUT", `${attempt}/scores`, { question: question.id, points, comment: "[تعليق المصحح]" }, whole.version)) as WholeAttempt;
    }
    return (await admin.send("POST", `${attempt}/release`, { total: 4 + 2 * points }, whole.version)) as WholeAttempt;
  };

  await test.step("a released result arrives once, and says nothing of the answers", async () => {
    expect(await written(first), "before the release").toEqual([]);
    expect((await give(5)).notice).toBe("waiting");
    await expect.poll(async () => (await written(first)).length, ARRIVES).toBe(1);
    expect((await written(first))[0]).toMatchObject({
      kind: "text",
      text: `نتيجة اختبار «${NAWAWI.title}»\n14 من 15 (93%) · ناجح`,
      button: "افتح حسابي",
      button_url: `${frontendOrigin()}/me`,
    });
    await expect.poll(async () => ((await admin.send("GET", attempt)) as WholeAttempt).notice).toBe("sent");
    expect(await written(second)).toEqual([]);
  });

  await test.step("the student blocks the bot: the result is there, and the page says that the connection ended", async () => {
    await telegram({ do: "block", chat: first });
    await admin.change("POST", attempt, "/reopening");
    await give(0);
    await expect.poll(async () => ((await admin.send("GET", attempt)) as WholeAttempt).notice, ARRIVES).toBe("failed");
    await page.reload();
    await expect(said(page)).toHaveText(words.dropped);
    await expect(page.getByTestId("own-exams")).toContainText("26%");
    await expectNoViolations(page, "the connection ended");
    expect(await written(first)).toHaveLength(1);
  });

  await test.step("connected again in another chat, and disconnected", async () => {
    await telegram({ do: "press_start", chat: second, payload: await connect(page) });
    await expect(said(page)).toHaveText(words.linked, SEEN);
    await line(page).getByRole("button", { name: words.unlink }).click();
    await expect(said(page)).toHaveText(words.unlinked);
    await page.reload();
    await expect(said(page)).toHaveText(words.unlinked);
    await admin.change("POST", attempt, "/reopening");
    expect((await give(1)).notice).toBeNull();
    expect(await written(second)).toEqual([]);
  });

  await api.close();
  await admin.close();
  await page.context().close();
});

test("without a bot the page has no line about Telegram, and one that is switched off meanwhile is said", async ({ browser }) => {
  const page = await phoneOf(browser, examinee(10));
  await expect(said(page)).toHaveText(words.unlinked);
  const admin = await signedInAdmin();
  const before = await admin.setSettings({ answers_by_telegram: false });
  try {
    const opened = page.context().waitForEvent("page");
    await line(page).getByRole("button", { name: words.link }).click();
    await expect(line(page).getByRole("alert")).toHaveText(words.off);
    // The empty window that waited for an address is gone.
    await expect.poll(async () => (await opened).isClosed()).toBe(true);
    await page.reload();
    await expect(page.getByTestId("account-name")).toBeVisible();
    await expect(line(page)).toHaveCount(0);
  } finally {
    await admin.setSettings(before);
    await admin.close();
  }
  await page.context().close();
});
