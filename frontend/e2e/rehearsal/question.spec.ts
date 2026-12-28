import fs from "fs";
import path from "path";
import { expect, test, type APIRequestContext, type Browser, type Page } from "@playwright/test";
import { askOnPage } from "../questions";
import { INVENTED_MICROPHONE, ready, speak, stop } from "../recorder";
import { PASSWORD, signIn } from "./sign-in";

/**
 * The browser's half of the search over everything (spec 006, T061, SC-008). Two people ask the sheikh, one by Telegram and
 * one by email; an admin answers, changes, publishes, takes back and publishes again. Then every page and every answer of the
 * API is read for the words of `deploy/test/askers.txt`. The part `question` of `deploy/test/rehearsal-server.sh` looks through
 * the server.
 */
test.use({ launchOptions: { args: INVENTED_MICROPHONE } });

const FIRST = { email: process.env.FIRST_EMAIL!, name: process.env.FIRST_NAME!, word: process.env.FIRST_WORD!, chat: Number(process.env.FIRST_CHAT) };
const SECOND = { email: process.env.SECOND_EMAIL!, name: process.env.SECOND_NAME!, word: process.env.SECOND_WORD! };
const TITLE = "سؤال تجريبي عن آداب المسجد";
const ANSWER = "[نص رد الشيخ]";

const said = (page: Page) => page.getByTestId("notice");
const deliveries = (page: Page) => page.getByTestId("deliveries").getByRole("listitem");
const phone = async (browser: Browser) => (await browser.newContext({ viewport: { width: 390, height: 844 } })).newPage();

/** The private part of the address after sending, without the number that the page is told behind it. */
function tokenOf(page: Page): string {
  const token = new URL(page.url()).pathname.split("/").at(-1)!;
  expect(token).toMatch(/^[\w-]{43}$/);
  return token;
}

/** Does something at the Telegram of the made-up world, or reads a chat there. */
async function telegram(order: Record<string, unknown>): Promise<{ button_url?: string }[]> {
  const answer = await fetch("https://api.telegram.org/do", { method: "POST", body: JSON.stringify(order) });
  const text = await answer.text();
  expect(answer.ok, text).toBe(true);
  return text ? JSON.parse(text) : [];
}

async function openQuestion(page: Page, word: string, tab = "new"): Promise<void> {
  await page.goto(`/admin/questions?tab=${tab}`);
  await page.getByTestId("question-line").filter({ hasText: word }).getByRole("link").click();
  await expect(page).toHaveURL(/\/admin\/questions\/[0-9a-f-]{36}/);
}

/** Where one of the words may be read, and why. Everywhere else none may. */
type Allowed = { place: RegExp; words: string[]; because: string };

type Read = { address: string; status: number; text: string };

const adminPage = (address: string) => /^\/admin(\/|$)/.test(address);

/**
 * Reads with GET, slowly enough for the limits of the site. Each page of the panel asks the API who reads it, and one
 * session may ask that 30 times a minute.
 */
async function readAll(who: APIRequestContext, addresses: string[], headers: Record<string, string> = {}): Promise<Read[]> {
  const read: Read[] = [];
  for (const address of addresses) {
    await new Promise((done) => setTimeout(done, adminPage(address) ? 3_000 : 200));
    const response = await who.get(address, { headers });
    // The bytes of a recording as well.
    read.push({ address, status: response.status(), text: (await response.body()).toString("utf-8") });
  }
  return read;
}

/** The address of each page in `src/app`. One with a part that changes needs an example here. */
function pages(examples: Record<string, string[]>): string[] {
  const app = path.join(__dirname, "../../src/app");
  const files = fs.readdirSync(app, { recursive: true, encoding: "utf-8" }).filter((file) => path.basename(file) === "page.tsx");
  const templates = files.map((file) => `/${path.dirname(file).split(path.sep).filter((part) => part !== "." && !/^\(.+\)$/.test(part)).join("/")}`);
  return addressesOf(templates, "[", examples);
}

/** The address of each GET in the list of routes of 001, which a test of the API keeps true. */
function routes(examples: Record<string, string[]>): string[] {
  const contract = fs.readFileSync(path.join(__dirname, "../../../specs/001-foundation-shell/contracts/http-api.md"), "utf-8");
  return addressesOf([...contract.matchAll(/^GET (\/\S+)$/gm)].map((found) => found[1]), ":", examples);
}

function addressesOf(templates: string[], mark: string, examples: Record<string, string[]>): string[] {
  expect(templates.length, "a list that is almost empty proves nothing").toBeGreaterThan(25);
  expect(Object.keys(examples).filter((example) => !templates.includes(example)), "examples of what is not there").toEqual([]);
  return templates.flatMap((template) => {
    const known = examples[template] ?? (template.includes(mark) ? [] : [template]);
    expect(known.length, `${template} needs an example`).toBeGreaterThan(0);
    return known;
  });
}

test("question: two people ask, are answered, and nobody else reads who asked or what they wrote", async ({ page, browser }) => {
  test.setTimeout(600_000);
  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });
  await page.goto("/admin/questions");
  await page.getByRole("switch", { name: "استقبال الأسئلة" }).click();
  await expect(page.getByTestId("question-intake").getByTestId("notice")).toHaveText("استقبال الأسئلة اتفتح.");

  // The first asks by Telegram, and presses Start there.
  const asker = await phone(browser);
  await expect(async () => {
    await asker.goto("/ask");
    await expect(asker.getByRole("radio", { name: "تليجرام" })).toBeVisible({ timeout: 3_000 });
  }).toPass({ timeout: 90_000 });
  await askOnPage(asker, { email: FIRST.email, name: FIRST.name, body: `سؤال تجريبي عن ${FIRST.word} والمسجد`, byTelegram: true });
  const firstToken = tokenOf(asker);
  // The page asks whether Start was pressed once its button was. Telegram itself is another program.
  await asker.context().route("https://t.me/**", (route) => route.fulfill({ contentType: "text/html", body: "<title>Telegram</title>" }));
  const [bot] = await Promise.all([asker.waitForEvent("popup"), asker.getByRole("link", { name: "اربط تليجرام" }).click()]);
  const start = new URL(bot.url()).searchParams.get("start");
  await bot.close();
  await telegram({ do: "press_start", chat: FIRST.chat, payload: start });
  await expect(asker.getByRole("status").filter({ hasText: /^تم الربط مع بوت / })).toBeVisible({ timeout: 20_000 });
  // The second asks by email.
  const other = await phone(browser);
  await askOnPage(other, { email: SECOND.email, name: SECOND.name, body: `سؤال تجريبي عن ${SECOND.word} والصلاة` });
  const secondToken = tokenOf(other);

  await openQuestion(page, SECOND.word);
  const secondID = page.url().split("/").at(-1)!;
  await page.getByRole("textbox", { name: "الرد المكتوب" }).fill(ANSWER);
  await page.getByRole("button", { name: "إرسال الرد" }).click();
  await expect(deliveries(page)).toHaveText([/^اتبعت بالإيميل · /], { timeout: 60_000 });

  await openQuestion(page, FIRST.word);
  const firstID = page.url().split("/").at(-1)!;
  await speak(page, 2);
  await stop(page).click();
  await expect(ready(page)).toBeVisible({ timeout: 60_000 });
  await page.getByRole("radio", { name: "قابل للنشر" }).check();
  await page.getByRole("button", { name: "إرسال الرد" }).click();
  await expect(deliveries(page)).toHaveText([/^اتبعت على تليجرام · /], { timeout: 60_000 });
  await page.getByRole("button", { name: "تعديل الرد" }).click();
  await page.getByRole("textbox", { name: "الرد المكتوب" }).fill(ANSWER);
  await page.getByRole("checkbox", { name: "ابعته تاني للسائل" }).check();
  await page.getByRole("button", { name: "عدّل", exact: true }).click();
  await expect(deliveries(page)).toHaveText([/^اتبعت على تليجرام · /, /^اتبعت على تليجرام · /], { timeout: 60_000 });

  const publishing = page.getByTestId("publishing");
  const publish = async () => {
    await publishing.getByRole("checkbox").check();
    await publishing.getByRole("button", { name: "نشر", exact: true }).click();
    await expect(said(page)).toHaveText("السؤال اتنشر في «سؤال وجواب».");
  };
  await publishing.getByRole("textbox", { name: /^عنوان السؤال/ }).fill(TITLE);
  await publish();
  await publishing.getByRole("button", { name: "شيله من الموقع" }).click();
  await page.getByTestId("take-back").getByRole("button", { name: "شيله" }).click();
  await expect(said(page)).toHaveText("السؤال اتشال من الموقع.");
  await publish();

  // Everybody hears it from the public address.
  const visitor = await phone(browser);
  await visitor.goto("/qa");
  await visitor.getByRole("link", { name: TITLE }).click();
  await expect(visitor.getByRole("heading", { level: 1 })).toHaveText(TITLE);
  const asked = visitor.waitForRequest((request) => /^https:\/\/media\.alshimy\.com\/answers\/[0-9a-f]{32}\/answer\.mp3$/.test(request.url()));
  await visitor.getByTestId("answer-player").getByRole("button", { name: "تشغيل" }).click();
  expect((await (await asked).response())?.ok()).toBe(true);
  const address = new URL(visitor.url()).pathname;

  // Now everything is read. A site without lessons answers 404 for one, and that is read as well.
  const nobody = "00000000-0000-4000-8000-000000000000";
  const json = async (path: string) => (await page.request.get(`/api/v1${path}`)).json();
  const series = (await json("/admin/series")).data?.[0]?.id ?? nobody;
  const item = (await json("/admin/items")).data?.[0]?.id ?? nobody;
  const slug = encodeURIComponent(/"slug":"([^"]+)"/.exec(JSON.stringify(await json("/series")))?.[1] ?? "none");
  const recording = (await json(`/admin/questions/${firstID}`)).answer.voice.id;
  const questions = [`/admin/questions/${firstID}`, `/admin/questions/${secondID}`];
  const links = [`/ask/track/${firstToken}`, `/ask/track/${secondToken}`, `/ask/track/${"x".repeat(43)}`];

  const allPages = pages({
    "/ask/track/[token]": links,
    "/qa/[address]": [address, "/qa/2"],
    "/qa": ["/qa", `/qa?q=${encodeURIComponent("المسجد")}`, `/qa?q=${encodeURIComponent("[نص")}`],
    "/search": ["/search", `/search?q=${encodeURIComponent("المسجد")}`],
    "/series/[slug]": [`/series/${slug}`],
    "/series/[slug]/[number]": [`/series/${slug}/1`],
    "/lectures/[slug]": ["/lectures/none"],
    "/category/[slug]": ["/category/none"],
    "/exams/[slug]": [`/exams/${slug}`],
    "/me/attempts/[id]": [`/me/attempts/${nobody}`],
    "/admin/questions": ["new", "drafts", "answered", "closed", "to_publish", "published"].map((tab) => `/admin/questions?tab=${tab}`),
    "/admin/questions/[id]": questions,
    "/admin/items/[id]": [`/admin/items/${item}`],
    "/admin/series/[id]": [`/admin/series/${series}`],
    "/admin/series/[id]/bulk-audio": [`/admin/series/${series}/bulk-audio`],
    "/admin/exams/[series]": [`/admin/exams/${series}`],
    "/admin/grading/[id]": [`/admin/grading/${nobody}`],
    "/admin/students/[id]": [`/admin/students/${nobody}`],
  });
  const allRoutes = routes({
    "/api/v1/public-questions/:number": ["/api/v1/public-questions/1", "/api/v1/public-questions/2"],
    // Words that only the two of them wrote find nothing, and the answer does not repeat them.
    "/api/v1/public-questions/search": [TITLE, FIRST.word, FIRST.name, SECOND.word].map((words) => `/api/v1/public-questions/search?q=${encodeURIComponent(words)}`),
    "/api/v1/search": [TITLE, FIRST.word, FIRST.name, SECOND.word].map((words) => `/api/v1/search?q=${encodeURIComponent(words)}`),
    "/api/v1/admin/questions": ["new", "drafts", "answered", "closed", "to_publish", "published"].map((tab) => `/api/v1/admin/questions?tab=${tab}`),
    "/api/v1/admin/questions/:id": questions.map((question) => `/api/v1${question}`),
    "/api/v1/admin/questions/:id/voice": [`/api/v1/admin/questions/${firstID}/voice`],
    "/api/v1/admin/uploads/multipart/requests/:requestID": [`/api/v1/admin/uploads/multipart/requests/${nobody}`],
    "/api/v1/admin/uploads/:id": [`/api/v1/admin/uploads/${recording}`],
    "/api/v1/admin/uploads/:id/multipart": [`/api/v1/admin/uploads/${recording}/multipart`],
    "/api/v1/admin/uploads/:id/multipart/verification": [`/api/v1/admin/uploads/${recording}/multipart/verification`],
    "/api/v1/admin/series/:id": [`/api/v1/admin/series/${series}`],
    "/api/v1/admin/series/:id/exam": [`/api/v1/admin/series/${series}/exam`],
    "/api/v1/admin/items/:id": [`/api/v1/admin/items/${item}`],
    "/api/v1/admin/attempts/:id": [`/api/v1/admin/attempts/${nobody}`],
    "/api/v1/admin/exams/:id/attempts": [`/api/v1/admin/exams/${nobody}/attempts`],
    "/api/v1/admin/exams/:id/attempts/file": [`/api/v1/admin/exams/${nobody}/attempts/file`],
    "/api/v1/admin/students/:id": [`/api/v1/admin/students/${nobody}`],
    "/api/v1/categories/:slug": ["/api/v1/categories/none"],
    "/api/v1/exams/:slug": [`/api/v1/exams/${slug}`],
    "/api/v1/me/exams/:slug": [`/api/v1/me/exams/${slug}`],
    "/api/v1/me/attempts/:id": [`/api/v1/me/attempts/${nobody}`],
    "/api/v1/lectures/:slug": ["/api/v1/lectures/none"],
    "/api/v1/series/:slug": [`/api/v1/series/${slug}`],
    "/api/v1/series/:slug/lessons": [`/api/v1/series/${slug}/lessons`],
    "/api/v1/series/:slug/index": [`/api/v1/series/${slug}/index`],
    "/api/v1/series/:slug/lessons/:number": [`/api/v1/series/${slug}/lessons/1`],
    "/api/v1/items/:id/playback": [`/api/v1/items/${item}/playback`],
  });
  const ofAdmins = (address: string) => /^(\/api\/v1)?\/admin(\/|$)/.test(address);
  const everything = [
    ...(await readAll(visitor.request, [...allPages, ...allRoutes, "/sitemap.xml", "/robots.txt"].filter((one) => !ofAdmins(one)))),
    ...(await readAll(page.request, [...allPages, ...allRoutes].filter(ofAdmins))),
  ];
  // The search of the site says first what it was asked for. Only what it found is looked through.
  for (const read of everything.filter(({ address }) => address.startsWith("/api/v1/search?"))) {
    const { query, ...found } = JSON.parse(read.text);
    expect(read.address).toBe(`/api/v1/search?q=${encodeURIComponent(query)}`);
    read.text = JSON.stringify(found);
  }
  const ofFirst = await readAll(visitor.request, ["/api/v1/question-track", "/api/v1/question-track/voice"], { "X-Tracking-Token": firstToken });
  const ofSecond = await readAll(visitor.request, ["/api/v1/question-track"], { "X-Tracking-Token": secondToken });
  // What the form shows beside the text of somebody who asks the same.
  await visitor.goto("/ask");
  const [similar] = await Promise.all([
    visitor.waitForResponse((response) => response.url().endsWith("/questions/similar")),
    visitor.getByRole("textbox", { name: "سؤالك" }).fill(`${TITLE} ${FIRST.word}`),
  ]);
  everything.push({ address: "/api/v1/questions/similar", status: similar.status(), text: await similar.text() });

  const words = [FIRST.email.split("@")[0], FIRST.name, FIRST.word, String(FIRST.chat), SECOND.email.split("@")[0], SECOND.name, SECOND.word, firstToken, secondToken];
  const look = (read: Read[], allowed: Allowed[]) =>
    read.flatMap(({ address, text }) =>
      words
        .filter((word) => text.toLowerCase().includes(word.toLowerCase()))
        .filter((word) => !allowed.some(({ place, words: may }) => place.test(address) && may.includes(word)))
        .map((word) => `${word} in ${address}`),
    );
  expect(
    look(everything, [
      { place: /^(\/api\/v1)?\/admin\/questions(\?|\/)/, words: [FIRST.name, FIRST.word, SECOND.name, SECOND.word], because: "an admin reads what was asked, and the name that was given for the answer" },
      { place: new RegExp(`^${links[0]}$`), words: [firstToken], because: "a page that says its own address" },
      { place: new RegExp(`^${links[1]}$`), words: [secondToken], because: "a page that says its own address" },
    ]),
  ).toEqual([]);
  expect(look(ofFirst, [{ place: /track$/, words: [FIRST.word], because: "whoever asked reads their own question, without address and name" }])).toEqual([]);
  expect(look(ofSecond, [{ place: /track$/, words: [SECOND.word], because: "the same" }])).toEqual([]);

  // What was read was the real thing.
  const text = (address: string) => everything.find((read) => read.address === address)!.text;
  expect(everything.filter(({ status }) => status === 429 || status >= 500).map((read) => `${read.status} ${read.address}`)).toEqual([]);
  expect(ofFirst.map(({ status }) => status)).toEqual([200, 200]);
  expect(ofFirst[0].text).toContain(FIRST.word);
  for (const shown of [FIRST.name, FIRST.word]) expect(text(`/api/v1/admin/questions/${firstID}`)).toContain(shown);
  for (const place of ["/", "/qa", address, "/api/v1/home", "/api/v1/public-questions", "/api/v1/public-questions/1"]) expect(text(place), place).toContain(TITLE);
  expect(text("/sitemap.xml")).toContain("/qa/1-");
  expect(similar.status()).toBe(200);
});

test("question-end: after 180 days only the question is left, and deleting leaves nothing of it", async ({ page, browser }) => {
  test.setTimeout(240_000);
  const link = (await telegram({ do: "messages", chat: FIRST.chat })).map((message) => message.button_url).find(Boolean)!;
  const asker = await phone(browser);
  await asker.goto(link);
  await expect(asker.getByTestId("answer")).toContainText(ANSWER);

  await signIn(page, PASSWORD);
  await expect(page).toHaveURL(/\/admin/, { timeout: 40_000 });
  for (const { word, name } of [FIRST, SECOND]) {
    await openQuestion(page, word, "answered");
    await expect(page.getByText(word)).toBeVisible();
    await expect(page.getByText(name)).toHaveCount(0);
    await page.getByRole("button", { name: "خيارات السؤال" }).click();
    await page.getByRole("menuitem", { name: "امسح السؤال نهائيًا" }).click();
    await page.getByTestId("delete-question").getByRole("button", { name: "امسح نهائيًا" }).click();
    await expect(page.getByTestId("deleted")).toHaveText("السؤال اتمسح نهائيًا.");
  }

  await asker.goto(link);
  await expect(asker.getByText("مفيش سؤال بالرابط ده.")).toBeVisible();
  await asker.goto("/qa");
  await expect(asker.getByRole("heading", { level: 2, name: "لسه مفيش أسئلة منشورة." })).toBeVisible();
});
