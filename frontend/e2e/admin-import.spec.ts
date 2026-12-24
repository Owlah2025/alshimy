import AxeBuilder from "@axe-core/playwright";
import type { Page } from "@playwright/test";
import { lessonPanel, lessonRow, saveLesson, uploadInto } from "./admin-content";
import { signedInAdmin } from "./public/admin-api";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { CHANNEL, MAIN_PLAYLIST, NEWEST_FIRST_PLAYLIST, OTHER_PLAYLIST, playlistLink, youTube } from "./youtube";
import { expect, test } from "./test";

/**
 * US1, US2 and US5 of spec 004 — a playlist becomes a series, new videos become lessons by themselves, and lessons whose
 * videos are gone are hidden or asked about (T019, T026, T042; quickstart A1, A2, A5). YouTube is the run's own fake: no
 * test ever talks to the real one.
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
    // US7: no lesson has a sound file, so the hours are those of the videos.
    await expect(site.locator("h1 + p")).toContainText("24 درسًا · 17 ساعة");
    await site.goto(`/series/${encodeURIComponent("سلسلة-تجريبية")}/1`);
    const data = await site.locator('script[type="application/ld+json"]').allTextContents();
    expect(data.join()).toMatch(/"@type":"VideoObject"[^}]*"duration":"PT1860S"/);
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
    await expect(lessonRow(page, "درس تجريبي 24")).toContainText("54 د");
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

test("a lesson whose video is gone is hidden, and an admin decides about it", async ({ context }) => {
  test.setTimeout(300_000);
  const playlist = "PLtestgone0001";
  const video = (n: number) => `testgone0${n}0`;
  await youTube({ do: "create_playlist", playlist, title: "سلسلة تجريبية بتنقص" });
  for (const n of [1, 2, 3, 4, 5]) {
    await youTube({ do: "add", playlist, video: video(n), title: `درس تجريبي ناقص ${n}`, duration_sec: 1200 });
  }
  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(DESKTOP);
  await page.goto("/admin/import");
  await preview(page, playlist);
  const settings = page.getByTestId("playlist-settings");
  await settings.getByLabel("العلم").selectOption({ label: "فقه" });
  await settings.getByRole("button", { name: "استورد 5 دروس" }).click();
  await page.getByTestId("playlist-done").getByRole("link", { name: "افتح محرر السلسلة" }).click();
  await expect(page.getByTestId("lessons-table").getByRole("row")).toHaveCount(6);
  const editor = page.url();

  const panel = lessonPanel(page);
  const review = panel.getByTestId("video-review");
  const open = async (n: number) => {
    await page.goto(`${editor}?lesson=${n}`);
    await expect(panel.getByRole("heading", { name: `تعديل الدرس ${n}` })).toBeVisible();
  };
  const row = (n: number) => lessonRow(page, `درس تجريبي ناقص ${n}`);
  const syncUntil = async (done: () => Promise<void>) => {
    await expect(async () => {
      await page.goto(editor);
      await page.getByRole("button", { name: "بيانات السلسلة" }).click();
      await page.getByTestId("series-youtube").getByRole("button", { name: "زامن دلوقتي" }).click();
      await expect(page.getByTestId("series-youtube").getByTestId("notice")).toHaveText(/./, { timeout: 5_000 });
      await done();
    }).toPass({ timeout: 90_000, intervals: [3_000] });
  };
  const visitor = await context.browser()!.newContext({ viewport: DESKTOP });
  const site = await visitor.newPage();
  const status = async (n: number) => (await site.goto(`/series/${encodeURIComponent("سلسلة-تجريبية-بتنقص")}/${n}`))?.status();

  await test.step("a lesson has sound beside its video", async () => {
    await open(2);
    await expect(panel.getByText("العنوان والوصف بيتحدّثوا من يوتيوب لحد ما تعدّلهم هنا.")).toBeVisible();
    await uploadInto(panel.getByTestId("lesson-audio"), "silent-3s.mp3");
    await saveLesson(page);
    await expect(panel.getByTestId("notice")).toHaveText("اتحفظ الدرس.");
  });

  await test.step("two videos leave YouTube, and their lessons leave the site", async () => {
    expect(await status(1)).toBe(200);
    await youTube({ do: "set", video: video(1), privacy: "private" });
    await youTube({ do: "delete", video: video(2) });
    await syncUntil(async () => {
      await expect(row(1)).toContainText("مخفي", { timeout: 1_000 });
      await expect(row(2)).toContainText("مخفي", { timeout: 1_000 });
    });
    await expect(row(1).getByTestId("needs-review")).toHaveText("محتاج مراجعة");
    await expect(row(3).getByTestId("needs-review")).toHaveCount(0);
    expect(await status(1)).toBe(404);
    expect(await status(2)).toBe(404);
    expect(await status(3)).toBe(200);
    await page.goto("/admin/series");
    await expect(page.getByRole("row").filter({ hasText: "سلسلة تجريبية بتنقص" }).getByTestId("needs-review")).toHaveText("محتاج مراجعة (2)");
  });

  await test.step("the one with sound goes on without its video", async () => {
    await open(2);
    await expect(review).toContainText("الفيديو مش موجود على يوتيوب، فالدرس اتخفى.");
    await expect(review.getByRole("button")).toHaveText(["انشره كده", "خليه صوت بس وانشره", "سيبه مخفي"]);
    await expectAccessible(page, "the box over a lesson");
    await page.setViewportSize(PHONE);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    await expectAccessible(page, "the box over a lesson on a phone");
    await page.setViewportSize(DESKTOP);
    // What is typed and not saved outlives the decision.
    await panel.getByLabel("وصف (اختياري)").fill("وصف تجريبي");
    await review.getByRole("button", { name: "خليه صوت بس وانشره" }).click();
    await expect(panel.getByTestId("notice")).toHaveText("اتنشر على الموقع.");
    await expect(review).toHaveCount(0);
    await expect(panel.getByLabel("وصف (اختياري)")).toHaveValue("وصف تجريبي");
    await expect(panel.getByRole("radio", { name: "بدون فيديو" })).toBeChecked();
    await expect(row(2)).toContainText("منشور");
    expect(await status(2)).toBe(200);
  });

  await test.step("the other one comes back when its video does, and an admin says so", async () => {
    await open(1);
    await expect(review.getByRole("button")).toHaveText(["انشره كده", "سيبه مخفي"]);
    await youTube({ do: "set", video: video(1), privacy: "public" });
    await syncUntil(async () => {
      await open(1);
      await expect(review).toContainText("الفيديو رجع على يوتيوب.", { timeout: 1_000 });
    });
    expect(await status(1)).toBe(404);
    await review.getByRole("button", { name: "انشره تاني" }).click();
    await expect(panel.getByTestId("notice")).toHaveText("اتنشر على الموقع.");
    expect(await status(1)).toBe(200);
  });
  await visitor.close();
  // Nothing after this test waits for this series.
  await page.goto(editor);
  await page.getByRole("button", { name: "بيانات السلسلة" }).click();
  const sync = page.getByTestId("series-youtube").getByRole("switch", { name: "مزامنة أوتوماتيك" });
  await sync.click();
  await expect(sync).not.toBeChecked();
});

test("when most of a series is missing, the site asks before it hides anything", async ({ context }) => {
  test.setTimeout(240_000);
  // Made by hand: no playlist knows these videos, and the daily check finds them.
  const videos = [1, 2, 3, 4].map((n) => `testheld0${n}0`);
  await youTube({ do: "create_playlist", playlist: "PLtestheld0001" });
  for (const video of videos) await youTube({ do: "add", playlist: "PLtestheld0001", video, title: "درس تجريبي" });
  for (const video of videos.slice(0, 3)) await youTube({ do: "set", video, privacy: "private" });
  const admin = await signedInAdmin();
  const { data: categories } = await admin.send("GET", "/categories");
  const series = await admin.send("POST", "/series", { title: "سلسلة تجريبية يدوية ناقصة", category_id: categories[0].id });
  for (const [index, video] of videos.entries()) {
    const lesson = await admin.send("POST", `/series/${series.id}/lessons`, {
      number: index + 1, title: `درس تجريبي يدوي ${index + 1}`, recorded_at: "2026-01-01",
      video_source: "youtube", youtube_url: `https://youtu.be/${video}`,
    });
    await admin.send("POST", `/items/${lesson.id}/state`, { state: "published" }, lesson.version);
  }

  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(DESKTOP);
  const box = page.getByTestId("missing-videos");
  await expect(async () => {
    await page.goto(`/admin/series/${series.id}`);
    await expect(box).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 150_000, intervals: [5_000] });

  await test.step("the question names the lessons, and the list has a label", async () => {
    await expect(box).toContainText("أكتر من نص دروس السلسلة فيديوهاتها مش موجودة. ماخفيناش حاجة. بص عليها على يوتيوب الأول.");
    await box.getByText("اعرض الدروس (3 دروس)").click();
    await expect(box.getByRole("listitem")).toHaveText(["1درس تجريبي يدوي 1", "2درس تجريبي يدوي 2", "3درس تجريبي يدوي 3"]);
    await expect(page.getByTestId("lessons-table").getByText("منشور")).toHaveCount(4);
    await expectAccessible(page, "the question");
    await page.setViewportSize(PHONE);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    await expectAccessible(page, "the question on a phone");
    await page.setViewportSize(DESKTOP);
    await page.goto("/admin/series");
    await expect(page.getByRole("row").filter({ hasText: "سلسلة تجريبية يدوية ناقصة" }).getByTestId("needs-review")).toHaveText("محتاج مراجعة");
    await page.goto(`/admin/series/${series.id}`);
  });

  const confirm = async (words: string) => {
    await box.getByRole("button", { name: words }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText("هنسأل يوتيوب تاني الأول.");
    await dialog.getByRole("button", { name: words }).click();
    await expect(dialog).toBeHidden();
  };
  const notice = page.getByTestId("notice");
  await test.step("one more is missing meanwhile: nothing is hidden, and the new number is shown", async () => {
    await page.route("**/confirm-missing", (route) =>
      route.fulfill({ status: 409, json: { type: "about:blank", title: "refused", status: 409, code: "MISSING_CHANGED", count: 4 } }),
    );
    await confirm("أيوه، اخفي 3 دروس");
    await expect(notice).toHaveText("العدد زاد وبقى 4. راجعهم تاني.");
    await page.unroute("**/confirm-missing");
  });

  await test.step("one is back when the admin confirms, and the others are hidden", async () => {
    await youTube({ do: "set", video: videos[0], privacy: "public" });
    await confirm("أيوه، اخفي 3 دروس");
    await expect(notice).toHaveText("اتخفى درسين.");
    await expect(box).toHaveCount(0);
    await expect(lessonRow(page, "درس تجريبي يدوي 1")).toContainText("منشور");
    await expect(lessonRow(page, "درس تجريبي يدوي 2")).toContainText("مخفي");
    await expect(lessonRow(page, "درس تجريبي يدوي 3").getByTestId("needs-review")).toBeVisible();
  });
  await admin.close();
});

test("when many lessons of the site are missing, the content page asks before it hides them", async ({ context }) => {
  test.setTimeout(300_000);
  // Lectures belong to no series, so nothing but the day's limit protects them.
  const videos = [1, 2, 3, 4].map((n) => `testlect0${n}0`);
  const titles = videos.map((_, index) => `محاضرة تجريبية ناقصة ${index + 1}`);
  await youTube({ do: "create_playlist", playlist: "PLtestlect0001" });
  for (const video of videos) {
    await youTube({ do: "add", playlist: "PLtestlect0001", video, title: "درس تجريبي" });
    await youTube({ do: "set", video, privacy: "private" });
  }
  const admin = await signedInAdmin();
  const { data: categories } = await admin.send("GET", "/categories");
  const { data: types } = await admin.send("GET", "/item-types");
  const made: { id: string }[] = [];
  for (const [index, video] of videos.entries()) {
    const lecture = await admin.send("POST", "/items", {
      item_type_id: types[0].id, category_id: categories[0].id, title: titles[index], recorded_at: "2026-01-01",
      video_source: "youtube", youtube_url: `https://youtu.be/${video}`,
    });
    made.push(await admin.send("POST", `/items/${lecture.id}/state`, { state: "published" }, lecture.version));
  }

  const page = await signInWithSeededSession(context, ADMIN);
  await page.setViewportSize(DESKTOP);
  const box = page.getByTestId("missing-videos");
  await expect(async () => {
    await page.goto("/admin/series");
    await expect(box).toBeVisible({ timeout: 2_000 });
    await expect(box).toContainText("4 دروس", { timeout: 1_000 });
  }).toPass({ timeout: 150_000, intervals: [5_000] });

  await test.step("the question is over the series and over the lectures, and names each one", async () => {
    await expect(box).toContainText("الموقع بيخفي لوحده 3 دروس في اليوم بالكتير");
    await box.getByText("اعرض الدروس (4 دروس)").click();
    await expect(box.getByRole("listitem")).toHaveText(titles.map((title) => `${title}مادة مفردة`));
    await expectAccessible(page, "the question");
    await page.setViewportSize(PHONE);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
    await expectAccessible(page, "the question on a phone");
    await page.setViewportSize(DESKTOP);
    await page.goto("/admin/series?tab=trash");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(box).toHaveCount(0);
    await page.goto("/admin/series?tab=items");
    await expect(box).toBeVisible();
  });

  await test.step("a second look hides none of them", async () => {
    // The time between two looks is as long as between two syncs here, and the check has a turn every minute.
    await page.waitForTimeout(75_000);
    for (const { id } of made) expect((await admin.send("GET", `/items/${id}`)).state).toBe("published");
  });

  await test.step("one is back when the admin confirms, and the others are hidden", async () => {
    await page.reload();
    await youTube({ do: "set", video: videos[0], privacy: "public" });
    await box.getByRole("button", { name: "أيوه، اخفي 4 دروس" }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: "أيوه، اخفي 4 دروس" }).click();
    await expect(page.getByTestId("notice")).toHaveText("اتخفى 3 دروس.");
    await expect(box).toHaveCount(0);
    const table = page.getByTestId("items-table");
    await expect(table.getByRole("row").filter({ hasText: titles[0] })).toContainText("منشور");
    await expect(table.getByRole("row").filter({ hasText: titles[1] })).toContainText("مخفي");
  });
  for (const { id } of made) {
    const { version } = await admin.send("GET", `/items/${id}`);
    await admin.send("DELETE", `/items/${id}`, undefined, version);
  }
  await admin.close();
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
