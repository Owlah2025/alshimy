import AxeBuilder from "@axe-core/playwright";
import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { CHANNEL, youTube } from "./youtube";

/**
 * US3 and US4 of spec 004 — the live screen on a phone: what YouTube is found to show, and a stream from Facebook or
 * Telegram that an admin puts on the site (T033, T037, T038; quickstart A3, A4). YouTube is the run's own fake, and the
 * players' addresses are answered here: no test talks to the real ones.
 */

const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 900 };
const BADGE = "الشيخ الشيمي مباشر الآن";
const VIDEO = "https://www.facebook.com/testpage/videos/1234567890";

test.describe.configure({ timeout: 150_000 });

const panel = (page: Page) => page.getByTestId("manual-live");
const detection = (page: Page) => page.getByTestId("live-detection");
const link = (page: Page) => page.getByLabel("رابط البث");
const start = (page: Page) => page.getByRole("button", { name: "ابدأ البث على الموقع" });
const stop = (page: Page) => page.getByRole("button", { name: "أوقف البث" });
const on = (page: Page) => page.getByTestId("manual-on");
const choose = (page: Page, platform: string) => page.getByRole("radio", { name: platform, exact: true }).check();

async function answerPlayers(context: BrowserContext): Promise<void> {
  await context.route(/^https:\/\/([a-z0-9-]+\.)*(youtube|youtube-nocookie|facebook)\.com\//, (route) =>
    route.fulfill({ contentType: "text/html", body: "<!doctype html><title>player</title><p>player</p>" }),
  );
}

async function openScreen(context: BrowserContext): Promise<Page> {
  await answerPlayers(context);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(PHONE);
  await page.goto("/admin/live");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("البث والإعلانات");
  return page;
}

async function setChannel(page: Page, value: string): Promise<void> {
  await page.goto("/admin/settings?tab=channels");
  await page.getByLabel("قناة يوتيوب").fill(value);
  await page.getByRole("button", { name: "حفظ التغييرات" }).click();
  await expect(page.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");
}

/** What a visitor without an account sees on the front page. */
async function visitor(context: BrowserContext): Promise<Page> {
  await answerPlayers(context);
  const page = await context.newPage();
  await page.setViewportSize(PHONE);
  await page.goto("/");
  return page;
}

async function expectAccessible(page: Page, label: string): Promise<void> {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
  }
  await page.emulateMedia({ colorScheme: "light" });
}

test.beforeEach(async () => {
  await youTube({ do: "clear" });
});

test.afterAll(async () => {
  await youTube({ do: "reset" });
});

test("a Facebook video is looked at first, started, seen on the front page and stopped", async ({ context, browser }) => {
  const page = await openScreen(context);
  await expect(page.getByRole("radio", { name: "فيسبوك", exact: true })).toBeChecked();

  await test.step("links that do not fit are refused beside the field", async () => {
    await start(page).click();
    await expect(page.locator("#live-url-error")).toHaveText("مطلوب.");
    for (const [address, words] of [
      ["http://www.facebook.com/testpage/videos/1", "ده مش رابط صحيح. لازم يبدأ بـ https://"],
      ["https://facebook.com.example.org/videos/1", "ده مش رابط فيسبوك."],
    ]) {
      await link(page).fill(address);
      await start(page).click();
      await expect(page.locator("#live-url-error")).toHaveText(words);
    }
    await link(page).fill("https://fb.watch/abc123/");
    await start(page).click();
    await expect(panel(page)).toContainText("الرابط المختصر ده مالوش مشغّل. اختار «كارت»، أو انسخ رابط الفيديو نفسه.");
    await expect(on(page)).toHaveCount(0);
  });

  await test.step("the preview is Facebook's own player, and starts nothing", async () => {
    await link(page).fill(VIDEO);
    await expect(page.getByTestId("live-preview")).toHaveCount(0);
    await page.getByRole("button", { name: "شوف المعاينة" }).click();
    await expect(page.getByTestId("live-preview").locator("iframe")).toHaveAttribute(
      "src",
      `https://www.facebook.com/plugins/video.php?href=${encodeURIComponent(VIDEO)}&show_text=false`,
    );
    expect((await (await page.request.get("/api/v1/live")).json()).live).toBeNull();
    await expectAccessible(page, "the form with a preview");
  });

  await page.getByLabel("عنوان").fill("درس تجريبي مباشر");
  await start(page).click();
  await expect(on(page)).toHaveText(new RegExp(`^الرئيسية بتعرض دلوقتي: ${BADGE} على فيسبوك · بيقف لوحده الساعة \\d{1,2}:\\d{2} [صم]$`));
  await expect(panel(page).getByRole("heading", { level: 2 })).toBeFocused();
  await expect(start(page)).toHaveCount(0);
  await expectAccessible(page, "a stream is on");

  const other = await browser.newContext();
  try {
    const home = await visitor(other);
    await expect(home.getByTestId("live-badge")).toHaveText(BADGE);
    await expect(home.getByRole("heading", { level: 1 })).toHaveText("درس تجريبي مباشر");
    await expect(home.getByTestId("hero")).toContainText("بث مباشر على فيسبوك");
    // Facebook is asked for nothing before the press.
    await expect(home.locator("iframe")).toHaveCount(0);
    await home.getByRole("button", { name: "شاهد البث المباشر" }).click();
    await expect(home.getByTestId("hero").locator("iframe")).toHaveAttribute("src", /^https:\/\/www\.facebook\.com\/plugins\/video\.php\?href=/);

    await stop(page).click();
    await expect(page.getByTestId("notice")).toHaveText("البث اليدوي وقف.");
    await expect(start(page)).toBeVisible();
    await home.goto("/");
    await expect(home.getByTestId("live-badge")).toHaveCount(0);
  } finally {
    await other.close();
  }
});

test("a Telegram link is a card, and another admin sees it, cannot start a second and stops it", async ({ context, browser }) => {
  const page = await openScreen(context);
  const other = await browser.newContext();
  const visitors = await browser.newContext();
  try {
    // Open before anything is on: it does not know yet.
    const second = await openScreen(other);
    await choose(second, "أخرى");
    await link(second).fill("https://live.example.org/lesson");

    await choose(page, "تليجرام");
    await expect(page.getByText("يظهر على الموقع", { exact: true })).toHaveCount(0);
    await link(page).fill("https://t.me/testchannel");
    await start(page).click();
    await expect(on(page)).toContainText(`${BADGE} على تليجرام`);

    await start(second).click();
    await expect(second.getByTestId("notice")).toHaveText("فيه بث شغال على الموقع بالفعل. أوقفه الأول لو عايز تبدأ غيره.");
    await expect(on(second)).toContainText(`${BADGE} على تليجرام`);

    const home = await visitor(visitors);
    await expect(home.getByRole("heading", { level: 1 })).toHaveText(`${BADGE} على تليجرام`);
    const button = home.getByRole("link", { name: "شاهد على تليجرام" });
    await expect(button).toHaveAttribute("href", "https://t.me/testchannel");
    await expect(button).toHaveAttribute("rel", "noopener");
    await expect(home.locator("iframe")).toHaveCount(0);

    await stop(second).click();
    await expect(start(second)).toBeVisible();
    // The first admin's page finds out by itself.
    await expect(start(page)).toBeVisible({ timeout: 30_000 });
    await expect(page.getByTestId("notice")).toHaveCount(0);
  } finally {
    await visitors.close();
    await other.close();
  }
});

test("the screen follows YouTube, says when it cannot, and a stream by hand comes first", async ({ context }) => {
  const page = await openScreen(context);
  await expect(detection(page)).toContainText("مفيش رابط لقناة يوتيوب في الإعدادات، فالبث مش هيظهر لوحده.");
  await detection(page).getByRole("link", { name: "افتح القنوات" }).click();
  await expect(page).toHaveURL(/tab=channels/);
  const line = page.getByLabel("قناة يوتيوب").locator("xpath=following-sibling::p");
  try {
    await setChannel(page, "https://www.youtube.com/watch?v=testvid0001");
    await expect(line).toHaveText("الرابط ده مش رابط قناة، فالبث مش هيظهر لوحده. افتح القناة على يوتيوب وانسخ رابطها.");
    await setChannel(page, CHANNEL);
    await expect(async () => {
      await page.reload();
      await expect(line).toHaveText("متوصلة · البث والدروس الجديدة بيتسحبوا لوحدهم", { timeout: 1_000 });
    }).toPass({ timeout: 40_000 });

    await page.goto("/admin/live");
    await expect(detection(page)).toContainText("يوتيوب: مفيش بث دلوقتي", { timeout: 30_000 });
    await expect(detection(page)).toContainText(/بيتفحص أوتوماتيك كل دقيقة ونص · آخر فحص (دلوقتي|من \d+ ثانية)/);
    await expect(page.getByTestId("live-usage")).toHaveText(/^المستهلك النهارده [\d,]+ من 10,000 وحدة$/);

    await youTube({ do: "start_live", video: "testlive101", title: "درس تجريبي من يوتيوب", viewers: 5 });
    await expect(detection(page)).toContainText("يوتيوب: فيه بث دلوقتي", { timeout: 40_000 });
    await expect(detection(page)).toContainText("درس تجريبي من يوتيوب");
    await expectAccessible(page, "a stream that was found");

    await choose(page, "أخرى");
    await link(page).fill("https://live.example.org/lesson");
    await start(page).click();
    await expect(on(page)).toContainText(BADGE);
    expect((await (await page.request.get("/api/v1/live")).json()).live.platform).toBe("other");
    await stop(page).click();
    await expect(start(page)).toBeVisible();
    expect((await (await page.request.get("/api/v1/live")).json()).live.youtube_id).toBe("testlive101");

    await youTube({ do: "fail", as: "500" });
    await expect(detection(page)).toContainText("يوتيوب مردش آخر مرة. هنجرّب تاني لوحدنا.", { timeout: 40_000 });
    await page.setViewportSize(DESKTOP);
    await expectAccessible(page, "YouTube does not answer, on a desktop");
  } finally {
    await youTube({ do: "work" });
    await setChannel(page, "");
  }
});
