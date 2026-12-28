import AxeBuilder from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";
import { strings } from "../src/lib/strings";
import { createSeries } from "./admin-content";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { expect, test } from "./test";

/** US5 — an admin builds the exam of a series (spec 007, T033). The questions are «سؤال تجريبي {n}» and nothing else. */

const words = strings.examBuilder;
const preview = strings.attempt.preview;
const WCAG = ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"];

let made = 0;
const seriesName = () => `سلسلة تجريبية ${Date.now() % 1_000_000}-${(made += 1)}`;

const form = (page: Page) => page.getByTestId("exam-question");
const rows = (page: Page) => page.getByTestId("exam-questions").getByRole("listitem");
const settings = (page: Page) => page.getByRole("complementary", { name: words.settings.aria });
const button = (within: Page | Locator, name: string) => within.getByRole("button", { name, exact: true });
/** Next's announcer of routes is an alert too. */
const notice = (within: Page | Locator) => within.getByTestId("notice");

/** A series of its own for each test, open and finished, with an empty exam. The page is left on the builder. */
async function newExam(page: Page, title = seriesName()): Promise<string> {
  await createSeries(page, title);
  const details = page.getByTestId("series-form");
  await details.getByLabel(strings.content.series.status).selectOption("completed");
  await details.getByLabel(strings.content.series.state).selectOption("published");
  await details.getByRole("button", { name: strings.content.series.save }).click();
  await expect(notice(details)).toHaveText(strings.content.series.saved);
  await page.getByRole("link", { name: strings.content.series.exam }).click();
  await expect(page).toHaveURL(/\/admin\/exams\/[0-9a-f-]{36}$/);
  await button(page, words.create).click();
  await expect(settings(page)).toBeVisible();
  return title;
}

async function save(page: Page) {
  await button(form(page), words.question.save).click();
  await expect(notice(form(page))).toHaveText(words.question.saved);
}

/** A choice of two, saved. */
async function addChoice(page: Page, number: number) {
  await button(page, words.add).click();
  await form(page).getByLabel(words.question.text).fill(`سؤال تجريبي ${number}`);
  await form(page).getByLabel(words.question.option(1), { exact: true }).fill("اختيار 1");
  await form(page).getByLabel(words.question.option(2), { exact: true }).fill("اختيار 2");
  await form(page).getByRole("radio", { name: words.question.rightAria("اختيار 2") }).check();
  await save(page);
}

async function expectNoViolations(page: Page, label: string) {
  const { violations } = await new AxeBuilder({ page }).withTags(WCAG).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), label).toEqual([]);
}

test("an exam with the three kinds, from nothing to published, with each missing thing named", async ({ context }) => {
  test.setTimeout(180_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });
  const title = await newExam(page);
  await expect(page.getByRole("heading", { level: 1, name: words.heading(title) })).toBeVisible();
  await expect(page.getByTestId("exam-state")).toHaveText("مسودة");
  const missing = page.getByTestId("exam-missing");

  await test.step("an empty exam cannot be published, and says why", async () => {
    await button(page, words.publish).click();
    await expect(missing.getByRole("listitem")).toHaveText([words.missing.questions, words.missing.duration, words.missing.attempts]);
    await button(missing, words.missing.duration).click();
    await expect(page.getByLabel(words.settings.duration)).toBeFocused();
  });

  await test.step("the settings are saved one by one", async () => {
    await page.getByLabel(words.settings.duration).fill("٢٠");
    await page.getByLabel(words.settings.duration).press("Enter");
    await expect(notice(settings(page))).toHaveText(words.settings.saved);
    // Two presses in a row are one more thing to save, and no conflict with oneself.
    await button(settings(page), words.settings.more).click();
    await button(settings(page), words.settings.more).click();
    await button(settings(page), words.settings.less).click();
    await settings(page).getByLabel(words.settings.attempts).selectOption({ label: "3 محاولات" });
    await settings(page).getByLabel(words.settings.pass).selectOption("70");
    await settings(page).getByRole("radio", { name: words.settings.reveals.each }).check();
    await expect(settings(page).getByText(words.settings.revealEach)).toBeVisible();
    await settings(page).getByRole("switch", { name: words.settings.shuffle }).click();
    await expect(settings(page).getByText(words.settings.inOrder)).toBeVisible();
    await expect(notice(settings(page))).toHaveText(words.settings.saved);
  });

  await test.step("a choice without the right answer, true or false, and an essay", async () => {
    await button(page, words.add).click();
    await expect(form(page).getByRole("heading", { name: words.question.number(1) })).toBeFocused();
    await form(page).getByLabel(words.question.text).fill("سؤال تجريبي 1");
    await form(page).getByLabel(words.question.option(1), { exact: true }).fill("اختيار 1");
    await form(page).getByLabel(words.question.option(2), { exact: true }).fill("اختيار 2");
    await form(page).getByLabel(words.question.option(3), { exact: true }).fill("اختيار 3");
    await save(page);
    // The fourth was left empty, so it is gone.
    await expect(form(page).getByTestId("exam-option")).toHaveCount(3);

    await button(page, words.add).click();
    await form(page).getByRole("radio", { name: words.kinds.true_false }).check();
    await form(page).getByLabel(words.question.text).fill("سؤال تجريبي 2");
    await form(page).getByRole("radio", { name: words.question.rightAria(words.question.true) }).check();
    await save(page);

    await button(page, words.add).click();
    await form(page).getByRole("radio", { name: words.kinds.essay }).check();
    await form(page).getByLabel(words.question.text).fill("سؤال تجريبي 3");
    await form(page).getByRole("button", { name: words.question.quick(10) }).click();
    await form(page).getByLabel(words.question.notes).fill("[نقاط الإجابة النموذجية]");
    await save(page);
    await expect(rows(page)).toHaveText([/1سؤال تجريبي 1اختيار · درجة/, /2سؤال تجريبي 2صح\/خطأ · درجة/, /3سؤال تجريبي 3مقالي · 10 درجات/]);
    await expect(page.getByTestId("exam-total")).toHaveText("المجموع 12 درجةالنجاح من 9");
  });

  await test.step("the one thing that is missing leads to its question", async () => {
    await button(page, words.publish).click();
    await expect(missing.getByRole("listitem")).toHaveText([words.missing.of(1, words.missing.right)]);
    await missing.getByRole("button").click();
    await expect(form(page).getByRole("heading", { name: words.question.number(1) })).toBeFocused();
    await form(page).getByRole("radio", { name: words.question.rightAria("اختيار 2") }).check();
    await save(page);
  });

  await test.step("the order changes", async () => {
    await expect(form(page).getByRole("button", { name: words.question.up })).toHaveAttribute("aria-disabled", "true");
    await form(page).getByRole("button", { name: words.question.down }).click();
    await expect(notice(form(page))).toHaveText(words.question.moved(2));
    await expect(rows(page).nth(1)).toContainText("سؤال تجريبي 1");
    await expect(rows(page).nth(1).getByRole("button")).toHaveAttribute("aria-pressed", "true");
  });

  await test.step("it is published, and all of it is there after a reload", async () => {
    await button(page, words.publish).click();
    await expect(page.getByText(words.published)).toBeVisible();
    await expect(page.getByTestId("exam-state")).toHaveText("منشور");
    await expect(missing).toHaveCount(0);
    await page.reload();
    await expect(page.getByTestId("exam-state")).toHaveText("منشور");
    await expect(page.getByLabel(words.settings.duration)).toHaveValue("21");
    await expect(settings(page).getByLabel(words.settings.attempts)).toHaveValue("3");
    await expect(settings(page).getByLabel(words.settings.pass)).toHaveValue("70");
    await expect(settings(page).getByRole("radio", { name: words.settings.reveals.each })).toBeChecked();
    await expect(settings(page).getByRole("switch", { name: words.settings.shuffle })).not.toBeChecked();
    await rows(page).nth(2).getByRole("button").click();
    await expect(form(page).getByLabel(words.question.notes)).toHaveValue("[نقاط الإجابة النموذجية]");
  });

  await test.step("a change waits for the next publishing, and can be taken back", async () => {
    await form(page).getByLabel(words.question.text).fill("سؤال تجريبي 3، بكلام تاني");
    await save(page);
    await expect(page.getByText(words.changedBadge)).toBeVisible();
    await button(page, words.discard).click();
    await page.getByRole("dialog").getByRole("button", { name: words.windows.discard.confirm }).click();
    await expect(page.getByText(words.discarded)).toBeVisible();
    await expect(page.getByText(words.changedBadge)).toHaveCount(0);
    await expect(rows(page).nth(2)).toContainText("سؤال تجريبي 3مقالي");

    await rows(page).nth(2).getByRole("button").click();
    await form(page).getByLabel(words.question.text).fill("سؤال تجريبي 3، بكلام تاني");
    await save(page);
    // Nobody took it yet, so nothing is asked.
    await button(page, words.publishChanges).click();
    await expect(page.getByText(words.changesPublished)).toBeVisible();
  });

  await test.step("it is in the list, and can be hidden", async () => {
    await button(page, words.close).click();
    await page.getByRole("dialog").getByRole("button", { name: words.windows.close.confirm }).click();
    await expect(page.getByText(words.closed)).toBeVisible();
    await page.getByRole("link", { name: words.title, exact: true }).first().click();
    const line = page.getByTestId("exams-table").getByRole("row").filter({ hasText: title });
    await expect(line).toContainText("مسودة");
    await line.getByRole("link").click();
    await expect(page.getByRole("heading", { level: 1, name: words.heading(title) })).toBeVisible();
  });

  await test.step("an exam that nobody took can be deleted", async () => {
    await button(settings(page), words.settings.remove).click();
    await page.getByRole("dialog").getByRole("button", { name: words.windows.remove.confirm }).click();
    await expect(page).toHaveURL(/\/admin\/exams$/);
    await expect(page.getByText(words.list.without)).toBeVisible();
    await expect(page.getByRole("button", { name: words.createAria(title) })).toBeVisible();
  });
});

test("the preview is the page of a student, without the answers, and sends nothing", async ({ context }) => {
  test.setTimeout(90_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 1440, height: 900 });
  await newExam(page);
  // Without a question there is nothing to see.
  await expect(button(page, preview.open)).toHaveCount(0);
  await addChoice(page, 1);
  await button(page, words.add).click();
  await form(page).getByRole("radio", { name: words.kinds.essay }).check();
  await form(page).getByLabel(words.question.text).fill("سؤال تجريبي 2");
  await form(page).getByLabel(words.question.notes).fill("[نقاط الإجابة النموذجية]");
  await save(page);

  const asked: string[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname.startsWith("/api/")) asked.push(`${request.method()} ${request.url()}`);
  });
  await button(page, preview.open).click();
  const shown = page.getByTestId("exam-preview");
  await expect(shown).toContainText(preview.note);
  const paper = shown.getByTestId("paper");
  await expect(paper).toContainText("السؤال 1 من 2");
  await paper.getByRole("radio", { name: "اختيار 1" }).check();
  await expect(shown.getByTestId("paper-answered")).toHaveText("1 متجاوب");
  await button(paper, strings.attempt.paper.next).click();
  await expect(paper.getByRole("heading", { name: "سؤال تجريبي 2" })).toBeFocused();
  await expect(shown).not.toContainText("نقاط الإجابة");
  await paper.getByLabel(strings.attempt.paper.answer).fill("إجابة تجريبية");
  await expectNoViolations(page, "the preview");
  await button(paper, strings.attempt.submit.button).click();
  const sure = page.getByTestId("submit-window");
  await expect(sure).toContainText(strings.attempt.submit.all);
  await button(sure, strings.attempt.submit.yes).click();
  await expect(shown).toHaveCount(0);

  // It begins anew each time, and Escape closes it.
  await button(page, preview.open).click();
  await expect(shown.getByTestId("paper-answered")).toHaveText("0 متجاوب");
  await page.keyboard.press("Escape");
  await expect(shown).toHaveCount(0);
  await expect(button(page, preview.open)).toBeFocused();
  expect(asked).toEqual([]);

  await test.step("what is not saved is asked about first, because the preview would not have it", async () => {
    await rows(page).first().getByRole("button").first().click();
    await form(page).getByLabel(words.question.text).fill("سؤال تجريبي 3");
    await button(page, preview.open).click();
    await expect(page.getByRole("dialog", { name: words.windows.leave.title })).toBeVisible();
    await expect(shown).toHaveCount(0);
  });
});

test("an unsaved question is not lost without a question", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await newExam(page);
  await addChoice(page, 1);
  await addChoice(page, 2);
  const text = form(page).getByLabel(words.question.text);
  await text.fill("سؤال تجريبي 2، من غير حفظ");
  const asked = page.getByRole("dialog", { name: words.windows.leave.title });

  for (const leave of [
    () => rows(page).first().getByRole("button").click(),
    () => button(page, words.add).click(),
    () => button(page, words.publish).click(),
    () => page.getByRole("link", { name: words.title, exact: true }).first().click(),
  ]) {
    await leave();
    await asked.getByRole("button", { name: strings.content.cancel }).click();
    await expect(asked).toHaveCount(0);
    await expect(text).toHaveValue("سؤال تجريبي 2، من غير حفظ");
  }
  // Settings and the order are about something else, and leave the text alone.
  await form(page).getByRole("button", { name: words.question.up }).click();
  await expect(notice(form(page))).toHaveText(words.question.moved(1));
  await expect(text).toHaveValue("سؤال تجريبي 2، من غير حفظ");

  await rows(page).last().getByRole("button").click();
  await asked.getByRole("button", { name: words.windows.leave.confirm }).click();
  await expect(text).toHaveValue("سؤال تجريبي 1");
  await expect(rows(page).first()).toContainText("سؤال تجريبي 2اختيار");
});

test("two admins: the second one learns of the first, and keeps the own text", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await newExam(page);
  await addChoice(page, 1);
  const other = await context.newPage();
  await other.goto(page.url());
  await other.getByLabel(words.settings.duration).fill("30");
  await other.getByLabel(words.settings.duration).press("Enter");
  await expect(notice(settings(other))).toHaveText(words.settings.saved);

  const text = form(page).getByLabel(words.question.text);
  await text.fill("سؤال تجريبي 1، من التاني");
  await button(form(page), words.question.save).click();
  await expect(notice(form(page))).toContainText(strings.content.errors.EDIT_CONFLICT);
  await expect(text).toHaveValue("سؤال تجريبي 1، من التاني");
  await other.reload();
  await expect(rows(other).first()).toContainText("سؤال تجريبي 1اختيار");
});

test("the builder on a phone, with the keyboard, and what a series that goes on says", async ({ context }) => {
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize({ width: 390, height: 844 });
  const title = await newExam(page);
  await addChoice(page, 1);
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  await expectNoViolations(page, "a choice");
  for (const kind of ["true_false", "essay"] as const) {
    await form(page).getByRole("radio", { name: words.kinds[kind] }).focus();
    await page.keyboard.press("Space");
    await expect(form(page).getByRole("radio", { name: words.kinds[kind] })).toBeChecked();
    await expectNoViolations(page, kind);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), kind).toBeLessThanOrEqual(0);
  }
  // Back to the first kind: nothing of it was lost, so nothing is unsaved.
  await form(page).getByRole("radio", { name: words.kinds.choice }).check();
  await expect(form(page).getByLabel(words.question.option(2), { exact: true })).toHaveValue("اختيار 2");
  await page.getByLabel(words.settings.duration).fill("10");
  await page.getByLabel(words.settings.duration).press("Enter");
  await expect(notice(settings(page))).toHaveText(words.settings.saved);
  await settings(page).getByLabel(words.settings.attempts).selectOption("1");
  await expect(notice(settings(page))).toHaveText(words.settings.saved);
  await button(page, words.publish).click();
  await expect(page.getByText(words.published)).toBeVisible();

  await page.getByRole("link", { name: title, exact: true }).click();
  await button(page, strings.content.series.details).click();
  const details = page.getByTestId("series-form");
  await details.getByLabel(strings.content.series.status).selectOption("ongoing");
  await expect(details.getByText(words.seriesReopened)).toBeVisible();
  await details.getByRole("button", { name: strings.content.series.save }).click();
  await expect(notice(details)).toHaveText(strings.content.series.saved);
  await page.getByRole("link", { name: strings.content.series.exam }).click();
  await expect(page.getByTestId("exam-waits")).toHaveText(words.seriesOngoing);
  // Next sends the title after the page when a link leads to it.
  await expect(page).toHaveTitle(new RegExp(words.title));
  await expectNoViolations(page, "a series that goes on");
});
