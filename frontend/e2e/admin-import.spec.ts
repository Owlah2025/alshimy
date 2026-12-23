import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { CHANNEL, MAIN_PLAYLIST, NEWEST_FIRST_PLAYLIST, OTHER_PLAYLIST, playlistLink, youTube } from "./youtube";

/**
 * US1 and US2 of spec 004 — a playlist becomes a series, and new videos become lessons by themselves (T019, T026; quickstart
 * A1, A2). YouTube is the run's own fake: no test ever talks to the
 * real one.
 */

const PHONE = { width: 390, height: 844 };
const DESKTOP = { width: 1440, height: 900 };

const link = (page: Page) => page.getByLabel("رابط الـplaylist");
const show = (page: Page) => page.getByRole("button", { name: "اعرض الفيديوهات" });
const rows = (page: Page) => page.getByTestId("playlist-table").getByRole("row");
const warnings = (page: Page) => page.getByTestId("playlist-warning");

async function preview(page: Page, playlist: string): Promise<void> {
  await link(page).fill(playlistLink(playlist));
  await show(page).click();
}

async function expectAccessible(page: Page, label: string): Promise<void> {
  const result = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(result.violations.map((violation) => `${violation.id}: ${violation.nodes.map((node) => node.target.join(" ")).join(", ")}`), label).toEqual([]);
}

async function setChannel(page: Page, value: string): Promise<void> {
  await page.goto("/admin/settings?tab=channels");
  await page.getByLabel("قناة يوتيوب").fill(value);
  await page.getByRole("button", { name: "حفظ التغييرات" }).click();
  await expect(page.getByTestId("notice")).toHaveText("اتحفظت التغييرات.");
}

test.beforeEach(async () => {
  await youTube({ do: "reset" });
  await youTube({ do: "work" });
});

test("an admin imports a playlist, and its series is on the site in the playlist's order", async ({ context }) => {
  test.setTimeout(120_000);
  // A telephone number in a description is not published (Q5).
  await youTube({ do: "set", video: "testvid0004", description: "للحجز: 0100 000 0000" });
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(DESKTOP);
  await page.goto("/admin/import");

  await test.step("the preview says what will be imported and why the rest will not", async () => {
    await preview(page, MAIN_PLAYLIST);
    await expect(page.getByRole("heading", { level: 2, name: "قناة تجريبية · سلسلة تجريبية" })).toBeVisible();
    await expect(page.getByTestId("playlist-preview").getByText("26 فيديو · هيتستورد 24")).toBeVisible();
    await expect(rows(page)).toHaveCount(11);
    await expect(rows(page).nth(1)).toContainText("درس تجريبي 1");
    await expect(rows(page).nth(1)).toContainText("1 يناير");
    await expect(rows(page).nth(1)).toContainText("31 د");
    await expect(rows(page).nth(1)).toContainText("هيتستورد");
    await expect(rows(page).nth(7)).toContainText("هيتجاهل: خاص");
    await expect(rows(page).nth(7).getByRole("cell").first()).toHaveText("—");
    // The number after a video that is left out has no gap.
    await expect(rows(page).nth(8).getByRole("cell").first()).toHaveText("7");

    await expect(page.getByText("و16 فيديو تاني.")).toBeVisible();
    await page.getByRole("button", { name: "اعرض الباقي" }).click();
    await expect(rows(page)).toHaveCount(27);
    await expect(rows(page).nth(19)).toContainText("هيتجاهل: التضمين مقفول");
    await expect(warnings(page)).toHaveCount(0);
  });

  await test.step("a phone keeps the number, the title and the state, and the page is accessible", async () => {
    await page.setViewportSize(PHONE);
    await expect(page.getByRole("columnheader", { name: "التاريخ" })).toBeHidden();
    await expect(rows(page).nth(1).getByRole("rowheader")).toContainText("1 يناير · 31 د");
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    await expectAccessible(page, "the preview on a phone");
    await page.setViewportSize(DESKTOP);
    await expectAccessible(page, "the preview on a desktop");
  });

  const settings = page.getByTestId("playlist-settings");
  await test.step("nothing is imported before a علم is chosen", async () => {
    await expect(settings.getByLabel("اسم السلسلة")).toHaveValue("سلسلة تجريبية");
    await expect(settings.getByRole("radio", { name: "جارية" })).toBeChecked();
    await expect(settings.getByRole("radio", { name: "بدون" })).toBeChecked();
    await expect(settings.getByRole("switch", { name: "مزامنة أوتوماتيك" })).toBeChecked();
    await expect(settings.getByRole("button", { name: "استورد 24 درس" })).toBeDisabled();
    await expect(settings.getByText("اختار العلم الأول.")).toBeVisible();
  });

  await test.step("the import answers with what it made", async () => {
    await settings.getByLabel("العلم").selectOption({ label: "فقه" });
    await settings.getByRole("button", { name: "استورد 24 درس" }).click();
    const done = page.getByTestId("playlist-done");
    await expect(done).toBeFocused();
    await expect(done).toContainText("اتعملت السلسلة: 24 درس منشور، و2 فيديو اتجاهلوا. المزامنة شغالة.");
    await expect(done).toContainText("درس واحد نزل من غير وصف لأن فيه رقم تليفون أو رابط واتساب: 4");
    await expect(link(page)).toHaveValue("");
    await expectAccessible(page, "after the import");
  });

  await test.step("a visitor sees the lessons, numbered without a gap", async () => {
    const visitor = await context.browser()!.newContext({ viewport: DESKTOP });
    const site = await visitor.newPage();
    await site.goto(`/series/${encodeURIComponent("سلسلة-تجريبية")}/7`);
    await expect(site.getByRole("heading", { level: 1 })).toContainText("درس تجريبي 8");
    await site.goto(`/series/${encodeURIComponent("سلسلة-تجريبية")}`);
    await expect(site.getByRole("heading", { level: 1 })).toContainText("سلسلة تجريبية");
    await expect(site.getByText("درس تجريبي 1", { exact: true })).toBeVisible();
    await visitor.close();
  });

  await test.step("the same playlist again leads to its series", async () => {
    await preview(page, MAIN_PLAYLIST);
    await expect(warnings(page)).toContainText("القائمة دي مستوردة قبل كده.");
    await expect(page.getByTestId("playlist-settings")).toHaveCount(0);
    await warnings(page).getByRole("link", { name: "افتح السلسلة" }).click();
    await expect(page).toHaveURL(/\/admin\/series\/[0-9a-f-]{36}$/);
    await expect(page.getByRole("heading", { level: 1, name: "سلسلة تجريبية" })).toBeVisible();
    await expect(page.getByTestId("lessons-table").getByRole("row")).toHaveCount(25);
  });
});

test("a new video becomes a lesson by itself, and an admin can ask for it or turn it off", async ({ context }) => {
  // The worker takes one series every 30 seconds, and the series of the test above is one too.
  test.setTimeout(300_000);
  const playlist = "PLtestsync0001";
  const slug = "سلسلة-تجريبية-تتزامن";
  const add = (video: string, title: string) => youTube({ do: "add", playlist, video, title, duration_sec: 1200 });
  await youTube({ do: "create_playlist", playlist, title: "سلسلة تجريبية تتزامن" });
  await add("testsync001", "درس تجريبي أول");
  await add("testsync002", "درس تجريبي تاني");
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(DESKTOP);
  await page.goto("/admin/import");
  await preview(page, playlist);
  const settings = page.getByTestId("playlist-settings");
  await settings.getByLabel("العلم").selectOption({ label: "فقه" });
  await settings.getByRole("button", { name: "استورد درسين" }).click();
  await page.getByTestId("playlist-done").getByRole("link", { name: "افتح محرر السلسلة" }).click();
  const lessons = page.getByTestId("lessons-table").getByRole("row");
  await expect(lessons).toHaveCount(3);

  const visitor = await context.browser()!.newContext({ viewport: DESKTOP });
  const site = await visitor.newPage();
  await test.step("a video that is added to the playlist is on the site without a press", async () => {
    await add("testsync003", "درس تجريبي تالت");
    await expect(async () => {
      await site.goto(`/series/${encodeURIComponent(slug)}/3`);
      await expect(site.getByRole("heading", { level: 1 })).toContainText("درس تجريبي تالت", { timeout: 2_000 });
    }).toPass({ timeout: 150_000, intervals: [5_000] });
  });

  const block = page.getByTestId("series-youtube");
  await test.step("«زامن دلوقتي» shows at once what is new", async () => {
    await page.reload();
    await expect(lessons).toHaveCount(4);
    await page.getByRole("button", { name: "بيانات السلسلة" }).click();
    await expect(block.getByRole("link", { name: "افتح القائمة على يوتيوب" })).toHaveAttribute("href", playlistLink(playlist));
    await expect(block.getByTestId("last-sync")).toHaveText(/^آخر مزامنة: /);
    // The worker may be at this series at the same moment, and then the admin presses again.
    const press = async (words: RegExp) => {
      await expect(async () => {
        await block.getByRole("button", { name: "زامن دلوقتي" }).click();
        await expect(block.getByTestId("notice")).toHaveText(words, { timeout: 5_000 });
      }).toPass({ timeout: 20_000, intervals: [1_000] });
    };
    await press(/^مفيش جديد\.$/);
    await add("testsync004", "درس تجريبي لسه بيتجهّز");
    await youTube({ do: "set", video: "testsync004", upload_status: "uploaded" });
    await press(/^مفيش جديد\.$/);
    await block.getByText("فيديوهات من غير دروس (1)").click();
    await expect(block.getByRole("listitem")).toHaveText(["درس تجريبي لسه بيتجهّزلسه بيتجهّز على يوتيوب"]);
    await expectAccessible(page, "the block of an imported series");
  });

  await test.step("with the sync off a new video changes nothing, and the lessons stay", async () => {
    const sync = block.getByRole("switch", { name: "مزامنة أوتوماتيك" });
    await sync.click();
    await expect(sync).not.toBeChecked();
    await expect(page.getByText("من يوتيوب · المزامنة مقفولة")).toBeVisible();
    await expect(block.getByRole("button", { name: "زامن دلوقتي" })).toHaveCount(0);
    await youTube({ do: "set", video: "testsync004", upload_status: "processed" });
    await add("testsync005", "درس تجريبي خامس");
    await expect(lessons).toHaveCount(4);

    // On again: the worker does not wait for the next half hour.
    await sync.click();
    await expect(page.getByText("متزامنة مع يوتيوب")).toBeVisible();
    await expect(async () => {
      await page.reload();
      await expect(lessons).toHaveCount(6, { timeout: 2_000 });
    }).toPass({ timeout: 150_000, intervals: [5_000] });
    await expect(lessons.nth(4)).toContainText("درس تجريبي لسه بيتجهّز");
  });

  await test.step("a playlist that is gone is said, and no lesson goes with it", async () => {
    await youTube({ do: "delete_playlist", playlist });
    await page.getByRole("button", { name: "بيانات السلسلة" }).click();
    await block.getByRole("button", { name: "زامن دلوقتي" }).click();
    await expect(block.getByTestId("sync-problem")).toHaveText("القائمة بقت خاصة أو اتمسحت من يوتيوب. الدروس زي ما هي، ومفيش جديد هينزل.");
    await expect(lessons).toHaveCount(6);
    // Nothing after this test waits for this series.
    await block.getByRole("switch", { name: "مزامنة أوتوماتيك" }).click();
    await expect(block.getByTestId("sync-problem")).toHaveCount(0);
  });
  await visitor.close();
});

test("the preview warns about the order and about another channel", async ({ context }) => {
  test.setTimeout(120_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(DESKTOP);
  await setChannel(page, CHANNEL);
  try {
    await page.goto("/admin/import");
    await preview(page, NEWEST_FIRST_PLAYLIST);
    await expect(warnings(page)).toHaveText(["أحدث فيديو في أول القائمة. لو الدرس الأول في الآخر، شغّل «ابدأ العد من آخر القائمة»."]);
    await expect(rows(page).nth(1)).toContainText("درس تجريبي 3");
    await expect(rows(page).nth(1).getByRole("cell").first()).toHaveText("1");
    await page.getByRole("switch", { name: "ابدأ العد من آخر القائمة" }).click();
    await expect(rows(page).nth(1).getByRole("cell").first()).toHaveText("3");
    await expect(rows(page).nth(3).getByRole("cell").first()).toHaveText("1");

    await preview(page, OTHER_PLAYLIST);
    await expect(warnings(page)).toHaveText([
      "القائمة دي من قناة «قناة تجريبية تانية»، مش القناة اللي في الإعدادات. اتأكد إنها دروس الشيخ قبل ما تستورد.",
    ]);

    await youTube({ do: "create_playlist", playlist: "PLtestmixed001" });
    await youTube({ do: "add", playlist: "PLtestmixed001", video: "testvid0001" });
    await youTube({ do: "add", playlist: "PLtestmixed001", video: "testvid0201" });
    await preview(page, "PLtestmixed001");
    await expect(warnings(page)).toHaveText(["فيديو واحد من قناة تانية، ومعلّم عليهم في الجدول."]);
    await expect(rows(page).nth(1)).not.toContainText("قناة تانية");
    await expect(rows(page).nth(2)).toContainText("قناة تانية");
  } finally {
    await setChannel(page, "");
  }
});

test("each failure has its own sentence, and changes nothing", async ({ context }) => {
  test.setTimeout(120_000);
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(DESKTOP);
  await page.goto("/admin/import");
  const field = page.locator("#playlist-url-error");
  const notice = page.getByTestId("notice");

  await test.step("links that are no playlist of the channel", async () => {
    await link(page).fill("https://www.youtube.com/watch?v=testvid0001");
    await show(page).click();
    await expect(field).toHaveText("ده مش رابط قائمة تشغيل. افتح القائمة نفسها على يوتيوب وانسخ رابطها.");
    await expect(link(page)).toHaveAttribute("aria-invalid", "true");
    await preview(page, "LL");
    await expect(field).toHaveText("القائمة دي بتاعة حسابك الشخصي على يوتيوب، ومحدش غيرك يقدر يشوفها.");
    await preview(page, "PLtestunknown1");
    await expect(field).toHaveCount(0);
    await expect(notice).toHaveText("القائمة دي خاصة أو مش موجودة. خليها عامة على يوتيوب وجرّب تاني.");
    await expect(link(page)).toHaveValue(playlistLink("PLtestunknown1"));
  });

  await test.step("YouTube stops answering in the middle of the import, and the admin presses again", async () => {
    await preview(page, OTHER_PLAYLIST);
    const settings = page.getByTestId("playlist-settings");
    await settings.getByLabel("العلم").selectOption({ label: "فقه" });
    await youTube({ do: "fail", as: "500" });
    await settings.getByRole("button", { name: "استورد 3 دروس" }).click();
    await expect(settings.getByTestId("notice")).toHaveText("يوتيوب مردش. مفيش حاجة اتغيرت، جرّب تاني.");
    await youTube({ do: "work" });
    await settings.getByRole("button", { name: "استورد 3 دروس" }).click();
    await expect(page.getByTestId("playlist-done")).toContainText("اتعملت السلسلة: 3 دروس منشورة. المزامنة شغالة.");
  });

  // Answered here: the real ones would close YouTube for the rest of the run, or need 1,001 videos.
  const answers: [status: number, body: Record<string, unknown>, headers: Record<string, string>, words: RegExp][] = [
    [422, { code: "PLAYLIST_TOO_LONG", count: 1240 }, {}, /^القائمة فيها 1240 فيديو، والحد 1000\.$/],
    [503, { code: "YOUTUBE_NOT_CONNECTED" }, {}, /^يوتيوب لسه مش متوصل بالموقع\.$/],
    [503, { code: "YOUTUBE_LIMIT_REACHED" }, { "Retry-After": "3600" }, /^وصلنا للحد اليومي ليوتيوب\. جرّب بعد الساعة \d{1,2}:\d{2} [صم]\.$/],
  ];
  for (const [status, body, headers, words] of answers) {
    await test.step(String(body.code), async () => {
      await page.route("**/api/v1/admin/youtube/playlist-previews", (route) =>
        route.fulfill({ status, headers, json: { type: "about:blank", title: "refused", status, ...body } }),
      );
      await preview(page, MAIN_PLAYLIST);
      await expect(notice).toHaveText(words);
      await page.unroute("**/api/v1/admin/youtube/playlist-previews");
    });
  }
});
