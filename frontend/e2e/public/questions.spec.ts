import AxeBuilder from "@axe-core/playwright";
import { request, type Page } from "@playwright/test";
import { ADMIN } from "../session/principals";
import { signInWithSeededSession } from "../session/sign-in";
import { signedInAdmin } from "./admin-api";
import { KAHF, NAWAWI } from "./pages";
import { expect, test } from "./test";

/** 006, US7 — what was asked helps everybody (QA artboard; D9 to D11, FR-033 to FR-036, SC-010). */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 } });

const QASR = "سؤال تجريبي عن قصر الصلاة في السفر القصير";
const JAM = "سؤال تجريبي عن الجمع بين الصلاتين في السفر";
/** The three published ones of the seed, by their numbers. */
const seeded = (number: number) => `5ec2e70a-0000-0000-0000-${String(899 + number).padStart(12, "0")}`;

const items = (page: Page) => page.getByTestId("question");
const answer = (page: Page) => page.getByTestId("answer");
const field = (page: Page) => page.getByRole("searchbox", { name: "ابحث في الأسئلة" });
const player = (page: Page) => page.getByTestId("answer-player");
const heard = (page: Page) => expect.poll(() => player(page).locator("audio").evaluate((sound: HTMLAudioElement) => sound.currentTime)).toBeGreaterThan(0.3);

async function expectAccessible(page: Page, label: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

test("the newest question is open, one is open at a time, and a title leads to its own page", async ({ page }) => {
  await page.goto("/qa");
  await expect(items(page)).toHaveCount(3);
  await expect(items(page).nth(0)).toContainText(/^سؤال تجريبي عن فضل سورة الكهفتفسيررد مكتوب ورد صوتي ورابط درس · \d+ /);
  await expect(items(page).nth(1)).toContainText(/فقهرد صوتي · \d+ /);
  await expect(answer(page)).toHaveCount(1);
  await expect(items(page).nth(0).getByTestId("answer")).toContainText("[نص رد الشيخ]");

  const last = page.getByRole("button", { name: `الرد على «${JAM}»` });
  await expect(last).toHaveAttribute("aria-expanded", "false");
  await last.focus();
  await page.keyboard.press("Enter");
  await expect(last).toHaveAttribute("aria-expanded", "true");
  await expect(answer(page)).toHaveCount(1);
  await expect(items(page).nth(2).getByTestId("answer")).toHaveText("سؤال تجريبي أطول، بكل اللي السائل كتبه عن السفر.[نص رد الشيخ]");
  await expectAccessible(page, "an open question");
  // A press beside the title closes it too. The button's own area lies over that line, so Playwright is told not to wait
  // for the words to be on top; the press still goes to whatever is there.
  await items(page).nth(2).getByText("رد مكتوب").click({ force: true });
  await expect(answer(page)).toHaveCount(0);

  await page.getByRole("link", { name: KAHF.title }).click();
  await expect(page).toHaveURL((url) => decodeURIComponent(url.pathname) === `/qa/${KAHF.address}`);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(KAHF.title);
});

test("a علم narrows the list, and its address holds it", async ({ page }) => {
  await page.goto("/qa");
  const chips = page.getByRole("navigation", { name: "العلوم" }).getByRole("link");
  await expect(chips).toHaveText(["الكل", "فقه", "تفسير"]);
  await chips.getByText("فقه").click();
  await expect(items(page)).toHaveCount(2);
  await expect(page).toHaveURL((url) => url.searchParams.get("category") === "فقه");
  await expect(page.locator('link[rel="canonical"]')).toHaveAttribute("href", /\/qa$/);

  await field(page).fill("السفر");
  await expect(page.getByRole("main").getByRole("status")).toHaveText("لقينا سؤالين");
  await field(page).fill("الكهف");
  await expect(page.getByRole("heading", { level: 2, name: "مفيش نتيجة. جرّب كلمة تانية." })).toBeVisible();
  await expectAccessible(page, "nothing found");
  await chips.getByText("الكل").click();
  await expect(items(page)).toHaveCount(1);
  await expect(items(page)).toContainText(KAHF.title);
  await field(page).fill("");
  await expect(items(page)).toHaveCount(3);
});

test("a search finds other spellings, is shared by its address, and says when it cannot answer", async ({ page }) => {
  await page.goto("/qa");
  await field(page).fill("قصر الصلاه");
  await expect(items(page)).toHaveCount(1);
  await expect(items(page)).toContainText(QASR);
  await items(page).getByRole("link", { name: QASR }).click();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(QASR);
  await page.goBack();
  await expect(field(page)).toHaveValue("قصر الصلاه");
  await expect(items(page)).toHaveCount(1);

  await page.route("**/api/v1/public-questions/search?*", (route) => route.fulfill({ status: 429, json: { code: "RATE_LIMITED" } }));
  await page.goto(`/qa?q=${encodeURIComponent("السفر")}`);
  await expect(page.getByTestId("search-error")).toContainText("بحثت كتير في وقت قصير");
  await page.unroute("**/api/v1/public-questions/search?*");
  await page.getByTestId("search-error").getByRole("button", { name: "حاول تاني" }).click();
  await expect(items(page)).toHaveCount(2);
});

test("a question has a page with its answer, what is like it, and the way to ask", async ({ page }) => {
  await page.goto(`/qa/${KAHF.address}`);
  await expect(page.getByText(/^رد مكتوب ورد صوتي ورابط درس · \d+ /)).toBeVisible();
  await expect(answer(page).getByRole("link", { name: /الحديث الثالث/ })).toHaveAttribute("href", `/series/${encodeURIComponent(NAWAWI.slug)}/3`);
  await expect(answer(page).getByRole("link", { name: /الحديث الثالث/ })).toContainText(`${NAWAWI.title} · من الدقيقة 12:40`);
  const related = page.locator("section", { has: page.getByRole("heading", { name: "أسئلة قريبة" }) }).getByRole("link");
  await expect(related.filter({ hasText: KAHF.title })).toHaveCount(0);
  await expect(page.getByRole("main").getByRole("link", { name: "اسأل الشيخ" })).toHaveAttribute("href", "/ask");

  await expect(page).toHaveTitle(new RegExp(`^${KAHF.title}`));
  await expect(page.locator('meta[name="description"]')).toHaveAttribute("content", "[نص رد الشيخ]");
  const data = JSON.parse((await page.locator('script[type="application/ld+json"]').textContent())!);
  expect(data["@type"]).toBe("BreadcrumbList");
  expect(data.itemListElement.map((step: { name: string }) => step.name)).toEqual(["الرئيسية", "سؤال وجواب", KAHF.title]);

  await page.getByRole("link", { name: "رجوع لسؤال وجواب" }).click();
  await expect(page).toHaveURL(/\/qa$/);
});

test("the number finds a question, and other words lead to its address", async ({ request: visitor, page }) => {
  for (const address of ["/qa/3", "/qa/3-", `/qa/3-${encodeURIComponent("عنوان-قديم")}`]) {
    const response = await visitor.get(address, { maxRedirects: 0 });
    // Not for ever: a title can become again what it was.
    expect(response.status(), address).toBe(307);
    expect(decodeURIComponent(response.headers().location), address).toMatch(new RegExp(`/qa/${KAHF.address}$`));
  }
  await page.goto("/qa/3");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(KAHF.title);
  for (const address of ["/qa/999", "/qa/0", "/qa/03", "/qa/3x", "/qa/x", "/qa?page=0", "/qa?page=2"]) {
    expect((await visitor.get(address)).status(), address).toBe(404);
  }
});

test("an answer is heard where it stands, and one thing plays at a time", async ({ page }) => {
  // The fifth lesson has no video, so its player is there at once.
  await page.goto(`/series/${NAWAWI.slug}/5`);
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  const lesson = page.getByTestId("player-slot");
  await page.getByTestId("bottom-nav").getByRole("link", { name: "اسأل الشيخ" }).click();
  await page.getByRole("link", { name: "الأجوبة" }).click();
  await expect(lesson.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();

  await player(page).getByRole("button", { name: "تشغيل" }).click();
  await heard(page);
  await expect(lesson.getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();
  await expect(player(page).getByRole("button", { name: /السرعة/ })).toHaveCount(0);
  await lesson.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect(player(page).getByRole("button", { name: "تشغيل" })).toBeVisible();

  // Another question: the one before it is silent, and nothing of it is remembered.
  await player(page).getByRole("button", { name: "تشغيل" }).click();
  await page.getByRole("button", { name: `الرد على «${QASR}»` }).click();
  await expect(player(page).getByRole("button", { name: "تشغيل" })).toBeVisible();
  await expect(page.getByTestId("answer-position")).toHaveText("0:00");
});

test.describe("when an admin takes it back", () => {
  let admin: Page;
  /** The file that everybody hears. */
  let recording = "";
  const publishing = () => admin.getByTestId("publishing");
  const title = () => publishing().getByRole("textbox", { name: /^عنوان السؤال/ });
  const said = () => admin.getByTestId("notice");

  test.beforeAll(async ({ browser }) => {
    admin = await signInWithSeededSession(await browser.newContext({ viewport: { width: 390, height: 844 } }), ADMIN);
  });
  test.afterAll(async () => admin.context().close());

  /** Where a visitor could find it: the front page, the list, the search and the site map. */
  async function places(page: Page, name: string, shown: boolean) {
    await page.goto("/");
    await expect(page.getByTestId("ask-section").getByRole("link", { name })).toHaveCount(shown ? 1 : 0);
    await page.goto("/qa");
    await expect(items(page).filter({ hasText: name })).toHaveCount(shown ? 1 : 0);
    await page.goto(`/search?q=${encodeURIComponent(name)}`);
    await expect(page.getByRole("main").getByRole("status")).toHaveText(shown ? "لقينا نتيجة واحدة" : `مفيش نتايج لكلمة «${name}»`);
    const map = await (await page.request.get("/sitemap.xml")).text();
    expect(map.includes("/qa/3-"), "the site map").toBe(shown);
  }

  test("it is gone from every place at once, and its recording from the public storage", async ({ page }) => {
    test.setTimeout(150_000);
    await page.goto(`/qa/${KAHF.address}`);
    const loaded = page.waitForRequest(/\/answers\/[0-9a-f]{32}\/answer\.mp3$/);
    await player(page).getByRole("button", { name: "تشغيل" }).click();
    await heard(page);
    recording = (await loaded).url();
    const outside = await request.newContext();
    expect((await outside.head(recording)).status()).toBe(200);
    await places(page, KAHF.title, true);

    await admin.goto(`/admin/questions/${seeded(3)}`);
    await publishing().getByRole("button", { name: "شيله من الموقع" }).click();
    await admin.getByTestId("take-back").getByRole("button", { name: "شيله" }).click();
    await expect(said()).toHaveText("السؤال اتشال من الموقع.");
    await expect(publishing()).toContainText("السؤال ده كان منشور واتشال من الموقع.");

    await places(page, KAHF.title, false);
    expect((await page.request.get(`/qa/${KAHF.address}`)).status()).toBe(404);
    // The worker looks every minute for what it has to take away.
    await expect.poll(async () => (await outside.head(recording)).ok(), { timeout: 90_000, intervals: [2_000] }).toBe(false);
    await outside.dispose();
  });

  test("published again with other words it has its old number, and old addresses lead to it", async ({ page }) => {
    const other = "سؤال تجريبي عن سورة الكهف يوم الجمعة";
    await admin.goto(`/admin/questions/${seeded(3)}`);
    // Its asker is forgotten, so no program can find the name any more.
    const gone = "اسم السائل اتمسح من عندنا، فالموقع مش هينبّهك لو اسمه مكتوب. دوّر عليه بنفسك في العنوان والنص والرد.";
    await expect(admin.getByTestId("name-gone")).toHaveText(gone);
    await expect(publishing().getByRole("checkbox")).toHaveAccessibleDescription(gone);
    await title().fill(`${other} 0100 123 4567`);
    await publishing().getByRole("button", { name: "نشر", exact: true }).click();
    await expect(publishing().getByText("اسمع واقرا الرد كله، وبعدها علّم على الخانة دي.")).toBeVisible();
    await publishing().getByRole("checkbox").check();
    await publishing().getByRole("button", { name: "نشر", exact: true }).click();
    const findings = admin.getByTestId("findings");
    await expect(findings).toContainText("0100 123 4567 · رقم في العنوان");
    await expect(findings).toBeFocused();
    await expectAccessible(admin, "something that may say who asked");
    await findings.getByRole("button", { name: "شيلها: 0100 123 4567" }).click();
    await expect(findings).toHaveCount(0);
    await expect(title()).toHaveValue(other);
    // The page asks the server for itself again, and Next.js makes a new title with it. CI met it once between the two.
    await admin.locator("title").evaluate((title) => title.setAttribute("data-earlier", ""));
    await publishing().getByRole("button", { name: "نشر", exact: true }).click();
    await expect(said()).toHaveText("السؤال اتنشر في «سؤال وجواب».");
    await expect(admin.locator("title[data-earlier]")).toHaveCount(0);
    await expect(admin).toHaveTitle(/^الأسئلة/);
    await expectAccessible(admin, "a question that is public");

    await places(page, other, true);
    await page.goto(`/qa/${KAHF.address}`);
    await expect(page).toHaveURL((url) => decodeURIComponent(url.pathname) === "/qa/3-سؤال-تجريبي-عن-سورة-الكهف-يوم-الجمعة");
    const loaded = page.waitForRequest(/\/answers\/[0-9a-f]{32}\/answer\.mp3$/);
    await player(page).getByRole("button", { name: "تشغيل" }).click();
    await heard(page);
    expect((await loaded).url(), "a new address").not.toBe(recording);

    await publishing().getByRole("button", { name: "عدّل الصياغة" }).click();
    await title().fill(KAHF.title);
    await publishing().getByRole("checkbox").check();
    await publishing().getByRole("button", { name: "احفظ الصياغة" }).click();
    await expect(said()).toHaveText("الصياغة اتغيّرت في الموقع.");
    await page.reload();
    await expect(page).toHaveURL((url) => decodeURIComponent(url.pathname) === `/qa/${KAHF.address}`);
  });

  test("an older one can stand first on the front page", async ({ page }) => {
    const first = page.getByTestId("ask-section").getByRole("listitem").first();
    await admin.goto(`/admin/questions/${seeded(1)}`);
    await publishing().getByRole("button", { name: "حطّه في الأول" }).click();
    await expect(said()).toHaveText("السؤال بقى في الأول على الصفحة الرئيسية.");
    await page.goto("/");
    await expect(first).toContainText(JAM);
    await publishing().getByRole("button", { name: "رجّعه مع الباقي" }).click();
    await expect(said()).toHaveText("السؤال رجع مع الباقي.");
    await page.goto("/");
    await expect(first).toContainText(KAHF.title);
  });

  test("with nothing published the pages say so, or say nothing", async ({ page }) => {
    const api = await signedInAdmin();
    const wordings: { id: string; wording: Record<string, unknown> }[] = [];
    try {
      for (const id of [1, 2, 3].map(seeded)) {
        const { version, publication, category } = await api.send("GET", `/questions/${id}`);
        await api.send("DELETE", `/questions/${id}/publication`, undefined, version);
        wordings.push({ id, wording: { title: publication.title, body: publication.body, category_id: category?.id ?? null, reviewed: true, despite: [] } });
      }
      await page.goto("/qa");
      await expect(page.getByRole("heading", { level: 2, name: "لسه مفيش أسئلة منشورة." })).toBeVisible();
      await expect(page.getByRole("navigation", { name: "العلوم" })).toHaveCount(0);
      await expectAccessible(page, "nothing is published");
      await page.goto("/");
      const card = page.getByTestId("ask-section");
      await expect(card.getByRole("link")).toHaveText(["اكتب سؤالك"]);
      expect((await page.request.get("/sitemap.xml")).ok()).toBe(true);
    } finally {
      for (const { id, wording } of wordings) {
        const { version } = await api.send("GET", `/questions/${id}`);
        await api.send("PUT", `/questions/${id}/publication`, wording, version);
      }
      await api.close();
    }
    await page.goto("/qa");
    await expect(items(page)).toHaveCount(3);
    await expect(items(page).first()).toContainText(KAHF.title);
  });
});
