import type { Page } from "@playwright/test";
import { strings } from "../../src/lib/strings";
import { examinee } from "../session/principals";
import {
  ageAttempt, answer, answerAll, attemptOf, essay, expectNoViolations, goTo, handIn, next, paper, phoneOf, question, requestsOf, saved, submitWindow,
  timer, words,
} from "./exam-room";
import { NAWAWI, SHUJA } from "./pages";
import { expect, test } from "./test";

/** US6 of 007 — a student takes an exam on a phone (FR-025 to FR-033, SC-004; D12 to D15). The questions are «سؤال تجريبي {n}». */

const startWindow = (page: Page) => page.getByTestId("start-window");
const start = (page: Page) => page.getByTestId("exam-start").getByRole("button", { name: words.start.now });
const says = (page: Page) => page.getByTestId("attempt-says");
const examPage = (series: { slug: string }) => `/exams/${encodeURIComponent(series.slug)}`;

/** Reads the seconds of the clock in the header. */
async function secondsLeft(page: Page): Promise<number> {
  const [minutes, seconds] = (await timer(page).textContent())!.split(":").map(Number);
  return minutes * 60 + seconds;
}

test("a student takes an exam with the three kinds of questions, through a cut line, a reload and a second device", async ({ browser }) => {
  test.setTimeout(150_000);
  const page = await phoneOf(browser, examinee(1));

  await test.step("the window says what begins now, and one can leave it", async () => {
    await page.goto(examPage(NAWAWI));
    await start(page).click();
    await expect(startWindow(page)).toContainText("الوقت هيبدأ دلوقتي: 20 دقيقة، ومحاولة من 3. جاهز؟");
    await startWindow(page).getByRole("button", { name: words.start.no }).click();
    await expect(startWindow(page)).toHaveCount(0);
    await expect(start(page)).toBeFocused();
    await start(page).click();
    await startWindow(page).getByRole("button", { name: words.start.yes }).click();
    await expect(page).toHaveURL(/\/me\/attempts\/[0-9a-f-]{36}$/);
  });
  const address = page.url();

  await test.step("the paper: the time runs, and nothing is at the bottom to press by mistake", async () => {
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(`اختبار ${NAWAWI.title}`);
    await expect(paper(page)).toContainText("السؤال 1 من 7");
    await expect(page.getByTestId("paper-answered")).toHaveText("0 متجاوب");
    expect(await secondsLeft(page)).toBeGreaterThan(19 * 60);
    await expect(page.getByTestId("bottom-nav")).toHaveCount(0);
    await expect(page.getByTestId("player-slot")).toHaveCount(0);
    await expect(page.getByTestId("site-footer")).toHaveCount(0);
    await expect(page.locator('meta[name="robots"][content*="noindex"]')).toHaveCount(1);
  });

  await test.step("the three kinds, each stored by itself", async () => {
    await goTo(page, 1);
    await expect(question(page)).toBeFocused();
    // Also from the mark of the question that is open already.
    await paper(page).getByRole("list", { name: words.paper.questions }).locator("[aria-current=step]").click();
    await expect(question(page)).toBeFocused();
    await expect(paper(page)).toContainText("اختيار · درجة واحدة");
    await answer(page);
    await expect(saved(page)).toContainText(words.saved.saving);
    await expect(saved(page)).toContainText(words.saved.saved);
    await goTo(page, 4);
    await expect(paper(page)).toContainText("صح أو خطأ · درجة واحدة");
    await answer(page);
    await goTo(page, 6);
    await expect(paper(page)).toContainText("سؤال مقالي · 5 درجات");
    await expect(paper(page)).toContainText(words.paper.byHand);
    await essay(page).fill("إجابة تجريبية أولى");
    await expect(paper(page)).toContainText("18 / 1500");
    await expect(saved(page)).toContainText(words.saved.saved);
    await expect(page.getByTestId("paper-answered")).toHaveText("3 متجاوب");
  });

  await test.step("without a connection the page says so, keeps what is typed, and sends it by itself", async () => {
    await page.context().setOffline(true);
    await essay(page).fill("إجابة تجريبية أولى، ومعاها كلام من غير نت");
    await expect(saved(page).getByRole("status")).toHaveText(words.saved.unsaved);
    await page.context().setOffline(false);
    await expect(saved(page)).toContainText(words.saved.saved);
    await expect(saved(page).getByRole("status")).toBeEmpty();
  });

  await test.step("a reload brings everything back, also what was typed a moment before it", async () => {
    await essay(page).fill("إجابة تجريبية أولى، وكلمة أخيرة");
    await page.reload();
    await goTo(page, 6);
    await expect(essay(page)).toHaveValue("إجابة تجريبية أولى، وكلمة أخيرة");
    await goTo(page, 1);
    await expect(page.getByRole("radio", { name: "اختيار 2" })).toBeChecked();
    await expect(page.getByTestId("paper-answered")).toHaveText("3 متجاوب");
  });

  await test.step("another device takes the attempt over, and this one takes it back", async () => {
    const other = await phoneOf(browser, examinee(1), { width: 1440, height: 900 });
    await other.goto(address);
    await goTo(other, 2);
    await answer(other);
    await expect(saved(other)).toContainText(words.saved.saved);

    // Whatever is typed here now belongs to the page that has the attempt.
    await answer(page, false);
    await expect(says(page)).toContainText(words.elsewhere.title);
    await expect(paper(page)).toHaveCount(0);
    await says(page).getByRole("button", { name: words.elsewhere.here }).click();
    await expect(page.getByTestId("paper-answered")).toHaveText("4 متجاوب");
    await expect(question(page)).toBeFocused();
    await goTo(page, 1);
    await expect(page.getByRole("radio", { name: "اختيار 2" })).toBeChecked();
    await expect(says(other)).toContainText(words.elsewhere.title, { timeout: 25_000 });
    await other.context().close();
  });

  await test.step("a clock of the device that jumps by three hours changes nothing", async () => {
    const before = await secondsLeft(page);
    await page.evaluate(() => {
      const real = Date.now;
      Date.now = () => real() + 3 * 3600_000;
    });
    await page.waitForTimeout(3_000);
    const after = await secondsLeft(page);
    expect(after).toBeLessThan(before);
    expect(after).toBeGreaterThan(before - 15);
  });

  await test.step("the window names the question that is empty, and submits", async () => {
    await answerAll(page);
    await goTo(page, 7);
    await essay(page).fill("  ");
    await expect(next(page)).toHaveCount(0);
    await handIn(page).click();
    await expect(submitWindow(page)).toContainText("لسه سؤال واحد من غير إجابة: 7.");
    await submitWindow(page).getByRole("button", { name: words.submit.no }).click();
    await expect(essay(page)).toBeVisible();
    await handIn(page).click();
    await submitWindow(page).getByRole("button", { name: words.submit.yes }).click();
    await expect(page.getByTestId("attempt-waiting")).toBeVisible();
    await expect(page.getByRole("heading", { level: 2 })).toHaveText(words.waiting.title);
    await expect(page.getByRole("heading", { level: 2 })).toBeFocused();
    await expect(page.getByTestId("attempt-waiting")).toContainText("5 من 5");
    await expect(page.getByTestId("attempt-waiting")).toContainText("بانتظار التصحيح · من 10");
    await expect(timer(page)).toHaveCount(0);
    await expect(page.getByTestId("bottom-nav")).toBeVisible();
    await expect(page.getByTestId("site-footer")).toBeVisible();
    expect(page.url()).toBe(address);
  });
  await page.context().close();
});

test("the paper opens without a press when the first questions of the page get no answer", async ({ browser }) => {
  const api = await requestsOf(examinee(2));
  const attempt = await api.begin(NAWAWI.slug);
  await api.close();
  const page = await phoneOf(browser, examinee(2));
  const refused = { session: 0, read: 0, holder: 0 };
  const refuseTwice = (name: keyof typeof refused, status: number) => async (route: import("@playwright/test").Route) => {
    if (refused[name] >= 2) return route.continue();
    refused[name] += 1;
    await route.fulfill({ status, contentType: "application/problem+json", body: JSON.stringify({ type: "about:blank", title: "", status, code: "UNAVAILABLE" }) });
  };
  await page.route("**/api/v1/session", refuseTwice("session", 503));
  await page.route(`**/api/v1/me/attempts/${attempt}`, refuseTwice("read", 503));
  await page.route(`**/api/v1/me/attempts/${attempt}/holder`, refuseTwice("holder", 502));
  await page.goto(`/me/attempts/${attempt}`);
  await expect(says(page)).toHaveText(words.opening);
  await expect(paper(page)).toBeVisible({ timeout: 25_000 });
  expect(refused).toEqual({ session: 2, read: 2, holder: 2 });

  // While it runs, the ways into the exam lead back to it.
  for (const path of [examPage(NAWAWI), `/series/${encodeURIComponent(NAWAWI.slug)}`]) {
    await page.goto(path);
    await page.getByRole("link", { name: words.start.goOn }).click();
    await expect(page).toHaveURL(new RegExp(`${attempt}$`));
    await expect(paper(page)).toBeVisible();
  }
  await page.context().close();
});

test("the time ends with the page open: what stands on it is handed in, and a screen reader hears of the last minutes", async ({ browser }) => {
  test.setTimeout(120_000);
  const api = await requestsOf(examinee(3));
  const attempt = await api.begin(SHUJA.slug);
  await api.close();
  ageAttempt(attempt, "8m52s");
  const page = await phoneOf(browser, examinee(3));
  await page.goto(`/me/attempts/${attempt}`);
  await expect(paper(page)).toBeVisible();
  const spoken = page.getByTestId("attempt-header").getByRole("status");
  await expect(spoken).toBeEmpty();
  await expect(timer(page)).not.toHaveAttribute("data-last", "true");
  await expect(spoken).toHaveText("باقي دقيقة واحدة", { timeout: 15_000 });
  await expect(timer(page)).toHaveAttribute("data-last", "true");
  await expectNoViolations(page, "the last minute");
  await answerAll(page);
  // The last answers are not stored yet when the time is over.
  await expect.poll(() => secondsLeft(page), { timeout: 70_000, intervals: [250] }).toBeLessThanOrEqual(1);
  await goTo(page, 1);
  await answer(page, false);
  await expect(page.getByTestId("attempt-graded")).toBeVisible({ timeout: 20_000 });
  await expect(page.getByTestId("attempt-graded")).toContainText("75%");
  await expect(page.getByTestId("attempt-graded")).toContainText("ناجح، بارك الله فيك");
  await page.context().close();
});

test("the time ends with the page closed: what was stored is handed in", async ({ browser }) => {
  const page = await phoneOf(browser, examinee(4));
  await page.goto(examPage(SHUJA));
  await start(page).click();
  await startWindow(page).getByRole("button", { name: words.start.yes }).click();
  await expect(paper(page)).toBeVisible();
  const attempt = attemptOf(page);
  await goTo(page, 1);
  await answer(page);
  await expect(saved(page)).toContainText(words.saved.saved);
  await page.goto("/me");
  ageAttempt(attempt, "11m");
  await page.goto(`/me/attempts/${attempt}`);
  const result = page.getByTestId("attempt-graded");
  await expect(result).toContainText("25%");
  await expect(result).toContainText(words.submittedBy.server);
  await expect(result).toContainText("المحاولة 1 من 2 · باقي لك 1");
  await page.context().close();
});

test("the time ends without a connection: the page says what counts, and shows the result when it is back", async ({ browser }) => {
  test.setTimeout(120_000);
  const api = await requestsOf(examinee(5));
  const attempt = await api.begin(SHUJA.slug);
  await api.close();
  ageAttempt(attempt, "9m45s");
  const page = await phoneOf(browser, examinee(5));
  await page.goto(`/me/attempts/${attempt}`);
  await goTo(page, 1);
  await answer(page);
  await expect(saved(page)).toContainText(words.saved.saved);
  await page.context().setOffline(true);
  await goTo(page, 2);
  await answer(page);
  await expect(says(page)).toHaveText(words.end.going, { timeout: 20_000 });
  await expect(paper(page)).toHaveCount(0);
  await expect(says(page)).toHaveText(words.end.late, { timeout: 40_000 });
  await page.context().setOffline(false);
  const result = page.getByTestId("attempt-graded");
  await expect(result).toContainText("25%", { timeout: 15_000 });
  await expect(result).toContainText(words.submittedBy.dropped);
  await page.context().close();
});

test("an exam is taken with the keyboard only", async ({ browser }) => {
  test.setTimeout(60_000);
  const page = await phoneOf(browser, examinee(6));
  await page.goto(examPage(SHUJA));
  await start(page).focus();
  await page.keyboard.press("Enter");
  await expect(startWindow(page)).toBeVisible();
  await tabTo(page, words.start.yes);
  await page.keyboard.press("Enter");
  await expect(paper(page)).toBeVisible();
  // The right ones of «شرح متن أبي شجاع»: اختيار 2, صح, اختيار 4, صح.
  for (const [number, down] of [[1, 1], [2, 0], [3, 3], [4, 0]]) {
    await expect(question(page)).toHaveText(`سؤال تجريبي ${number}`);
    await tabTo(page, null);
    await page.keyboard.press("Space");
    for (let i = 0; i < down; i += 1) await page.keyboard.press("ArrowDown");
    await tabTo(page, number === 4 ? words.submit.button : words.paper.next);
    await page.keyboard.press("Enter");
  }
  await expect(submitWindow(page)).toContainText(words.submit.all);
  await tabTo(page, words.submit.yes);
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("attempt-graded")).toContainText("100%");
  await page.context().close();

  /** Goes on with Tab to the button with these words, or to the first option. */
  async function tabTo(where: Page, name: string | null) {
    for (let i = 0; i < 20; i += 1) {
      await where.keyboard.press("Tab");
      const at = await where.evaluate(() => {
        const now = document.activeElement as HTMLElement | null;
        return { radio: now instanceof HTMLInputElement && now.type === "radio", text: now?.textContent?.trim() ?? "" };
      });
      if (name === null ? at.radio : at.text === name) return;
    }
    throw new Error(`Tab does not reach ${name ?? "the options"}.`);
  }
});

test("a lesson that plays goes on beside the exam, without its player", async ({ browser }) => {
  const api = await requestsOf(examinee(7));
  await api.begin(NAWAWI.slug);
  await api.close();
  const page = await phoneOf(browser, examinee(7));
  await page.goto(`/series/${encodeURIComponent(NAWAWI.slug)}/5`);
  await page.getByTestId("audio-panel").getByRole("button", { name: strings.public.player.play, exact: true }).click();
  const at = () => page.getByTestId("audio").evaluate((audio: HTMLAudioElement) => audio.currentTime);
  await expect.poll(at).toBeGreaterThan(0.5);
  await page.getByRole("link", { name: words.start.goOn }).click();
  await expect(paper(page)).toBeVisible();
  await expect(page.getByTestId("player-slot")).toHaveCount(0);
  const before = await at();
  await expect.poll(at).toBeGreaterThan(before);
  await page.getByTestId("attempt-header").getByRole("link", { name: words.back }).click();
  await expect(page).toHaveURL(examPage(NAWAWI));
  await expect(page.getByTestId("player-slot")).toBeVisible();
  await page.context().close();
});

test("the paper and its window pass axe, with an answer chosen and with a text", async ({ browser }) => {
  const api = await requestsOf(examinee(8));
  const attempt = await api.begin(NAWAWI.slug);
  await api.close();
  const page = await phoneOf(browser, examinee(8));
  await page.goto(`/me/attempts/${attempt}`);
  await goTo(page, 1);
  await answer(page);
  await expect(saved(page)).toContainText(words.saved.saved);
  await expectNoViolations(page, "a choice");
  await goTo(page, 6);
  await expectNoViolations(page, "an essay");
  await handIn(page).click();
  await expect(submitWindow(page)).toBeVisible();
  await expectNoViolations(page, "the window");
  await page.context().close();
});
