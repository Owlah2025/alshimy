import AxeBuilder from "@axe-core/playwright";
import type { Locator, Page } from "@playwright/test";
import { expect, test } from "./test";
import { lessonPanel, lessonRow, saveLesson, uploadInto } from "./admin-content";
import { makeFilm, whileTheWorkerStands } from "./films";
import { signedInAdmin } from "./public/admin-api";
import { newSeries, putFilm } from "./public/film-lessons";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";

/**
 * US4 and US5 of spec 005 — from YouTube to our film and back, what a visitor sees in between, and a film without a
 * sound (FR-019, FR-022, D12, D14, D16, D20).
 */

const FIRST = "https://www.youtube.com/watch?v=testvid0001";
const box = (page: Page): Locator => lessonPanel(page).getByTestId("own-video");
const source = (page: Page, name: string): Locator => lessonPanel(page).getByRole("radio", { name });
const link = (page: Page): Locator => lessonPanel(page).getByLabel("رابط الفيديو");
const title = (page: Page): Locator => lessonPanel(page).getByLabel("العنوان", { exact: true });
const notice = (page: Page): Locator => lessonPanel(page).getByTestId("notice");
const question = (page: Page): Locator => page.getByRole("dialog");
/** The columns are number, title (a row heading), video, sound and state. */
const cell = (page: Page, name: string, column: number) => lessonRow(page, name).getByRole("cell").nth(column);

/** Chooses a film in the open form, and stops when the server has all of it. What is typed then comes before the film. */
async function sendWhile(page: Page, file: string, type: () => Promise<void>): Promise<void> {
  await whileTheWorkerStands(async () => {
    await source(page, "فيديو مرفوع").check();
    await box(page).locator('input[type="file"]').setInputFiles(file);
    await expect(box(page)).toHaveAttribute("data-state", "checking", { timeout: 30_000 });
    await type();
  });
}

async function expectAccessible(page: Page, label: string): Promise<void> {
  const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), label).toEqual([]);
}

test("a lesson goes from YouTube to our film and back, and an open form loses nothing", async ({ context }, testInfo) => {
  test.setTimeout(300_000);
  const film = makeFilm(testInfo.outputPath("درس تجريبي.mp4"));
  const admin = await signedInAdmin();
  const series = await newSeries(admin, "سلسلة رايح جاي", ["درس تجريبي أول", "درس تجريبي تاني"]);
  const [lesson, other] = series.items;
  for (const id of series.items) await admin.change("PATCH", `/items/${id}`, "", { video_source: "youtube", youtube_url: FIRST });
  await series.publish();
  const page = await signInWithSeededSession(context, ADMIN);
  const seen = async (number: number) => (await (await page.request.get(`/api/v1/series/${encodeURIComponent(series.slug)}/lessons/${number}`)).json()) as {
    video: { source: string; youtube_id?: string } | null;
    audio: object | null;
  };
  const shows = async (number: number) => {
    const { video } = await seen(number);
    return video && (video.youtube_id ?? video.source);
  };
  await page.goto(`/admin/series/${series.id}?lesson=1`);
  await expect(source(page, "يوتيوب")).toBeChecked();

  await test.step("the film comes while the form is open: the source follows, what was typed stays, and it is no conflict", async () => {
    await sendWhile(page, film, async () => {
      await title(page).fill("درس تجريبي باسم جديد");
      expect(await shows(1), "a visitor still sees the old video").toBe("testvid0001");
    });
    await expect(box(page)).toHaveAttribute("data-state", "ready", { timeout: 60_000 });
    await expect(source(page, "فيديو مرفوع")).toBeChecked();
    await expect(cell(page, "درس تجريبي أول", 1)).toContainText("مرفوع · جاهز");
    await expect(cell(page, "درس تجريبي أول", 2)).toHaveText("مستخرج تلقائي من الفيديو");
    expect(await shows(1)).toBe("own");
    await expect(title(page)).toHaveValue("درس تجريبي باسم جديد");
    await saveLesson(page);
    await expect(notice(page)).toHaveText("اتحفظ الدرس.");
    await expect(question(page)).toHaveCount(0);
    expect(await shows(1)).toBe("own");
  });

  await test.step("the film and its sound are tried in the form, and nothing is loaded before", async () => {
    const asked: string[] = [];
    page.on("request", (request) => asked.push(request.url()));
    await expect(box(page).locator("video")).toHaveCount(0);
    expect(asked.filter((url) => url.includes("/hls/"))).toEqual([]);
    await box(page).getByRole("button", { name: "شغّل الفيديو" }).click();
    await expect.poll(() => box(page).locator("video").evaluate((video: HTMLVideoElement) => video.currentTime)).toBeGreaterThan(0.2);
    const sound = lessonPanel(page).getByTestId("lesson-audio");
    await sound.getByRole("button", { name: "اسمعه" }).click();
    await expect.poll(() => sound.locator("audio").evaluate((audio: HTMLAudioElement) => audio.currentTime)).toBeGreaterThan(0.2);
    await expectAccessible(page, "the film and the sound in the form");
  });

  await test.step("back to YouTube: the link is there, the window asks, and «إلغاء» changes nothing", async () => {
    await source(page, "يوتيوب").check();
    await expect(link(page)).toHaveValue(FIRST);
    await saveLesson(page);
    await expect(question(page)).toContainText("ترجّع الدرس ليوتيوب؟");
    await expect(question(page)).toContainText("الفيديو المرفوع هيتشال من الدرس، ومعاه الصوت المستخرج منه، وهيتمسح بعد 30 يوم.");
    await expectAccessible(page, "the window of D14");
    await question(page).getByRole("button", { name: "إلغاء" }).click();
    expect(await shows(1)).toBe("own");
    await saveLesson(page);
    await question(page).getByRole("button", { name: "رجّعه ليوتيوب" }).click();
    await expect(notice(page)).toHaveText("اتحفظ الدرس.");
    expect(await shows(1)).toBe("testvid0001");
    await expect(cell(page, "درس تجريبي باسم جديد", 1)).toContainText("يوتيوب");
    await expect(cell(page, "درس تجريبي باسم جديد", 1)).not.toContainText("مرفوع");
  });

  await test.step("a link that was typed before the film came asks too, and is stored", async () => {
    await sendWhile(page, film, async () => {
      await source(page, "يوتيوب").check();
      await expect(lessonPanel(page).getByTestId("own-video-on-its-way")).toBeVisible();
      await link(page).fill("https://youtu.be/testvid0002");
    });
    await expect(cell(page, "درس تجريبي باسم جديد", 1)).toContainText("مرفوع · جاهز", { timeout: 60_000 });
    await expect(source(page, "يوتيوب")).toBeChecked();
    await expect(link(page)).toHaveValue("https://youtu.be/testvid0002");
    await saveLesson(page);
    await question(page).getByRole("button", { name: "رجّعه ليوتيوب" }).click();
    await expect(notice(page)).toHaveText("اتحفظ الدرس.");
    expect(await shows(1)).toBe("testvid0002");
  });

  await test.step("two numbers are swapped after the film came, and a title is saved without a conflict", async () => {
    await sendWhile(page, film, () => lessonPanel(page).getByLabel("الرقم").fill("2"));
    await expect(box(page)).toHaveAttribute("data-state", "ready", { timeout: 60_000 });
    await expect(lessonPanel(page).getByLabel("الرقم")).toHaveValue("2");
    await saveLesson(page);
    await lessonPanel(page).getByRole("button", { name: "تبديل مع الدرس 2" }).click();
    await expect(notice(page)).toHaveText("الرقمين اتبدلوا.");
    await title(page).fill("درس تجريبي بعد التبديل");
    await saveLesson(page);
    await expect(notice(page)).toHaveText("اتحفظ الدرس.");
    expect(await shows(2)).toBe("own");
    expect(await shows(1)).toBe("testvid0001");
  });

  await test.step("a title that another admin changed meanwhile is still a conflict", async () => {
    await title(page).fill("عنوان المشرف الأول");
    await admin.change("PATCH", `/items/${lesson}`, "", { title: "عنوان المشرف التاني" });
    await saveLesson(page);
    await expect(notice(page)).toContainText("اتعدّل من حد تاني؛ حدّث الصفحة");
    await page.goto(`/admin/series/${series.id}?lesson=2`);
    await expect(title(page)).toHaveValue("عنوان المشرف التاني");
  });

  await test.step("«شيل»: a published lesson is not left with nothing, and a sound file by hand stays", async () => {
    await box(page).getByRole("button", { name: "شيل" }).click();
    await expect(source(page, "بدون فيديو")).toBeChecked();
    await saveLesson(page);
    await expect(notice(page)).toHaveText("مينفعش تنشر من غير فيديو أو ملف صوت.");
    await expect(question(page)).toHaveCount(0);
    expect(await shows(2)).toBe("own");

    const sound = lessonPanel(page).getByTestId("lesson-audio");
    await uploadInto(sound, "silent-3s.mp3");
    await saveLesson(page);
    await expect(question(page)).toContainText("تشيل الفيديو؟");
    await expect(question(page)).not.toContainText("الصوت المستخرج");
    await question(page).getByRole("button", { name: "شيل الفيديو" }).click();
    await expect(notice(page)).toHaveText("اتحفظ الدرس.");
    const left = await seen(2);
    expect([left.video, left.audio !== null]).toEqual([null, true]);
  });

  await test.step("a sound file by hand goes, and the one of the film is back", async () => {
    await sendWhile(page, film, async () => undefined);
    await expect(box(page)).toHaveAttribute("data-state", "ready", { timeout: 60_000 });
    const sound = lessonPanel(page).getByTestId("lesson-audio");
    await expect(sound).toContainText("silent-3s.mp3");
    await sound.getByRole("button", { name: "شيل" }).click();
    await expect(sound).toContainText("مستخرج تلقائي من الفيديو");
    await expect(sound).toContainText("رجع الصوت المستخرج من الفيديو.");
    await saveLesson(page);
    await expect(notice(page)).toHaveText("اتحفظ الدرس.");
    expect((await seen(2)).audio).toMatchObject({ url: expect.stringMatching(/\/hls\/[0-9a-f]{24}\/sound\.mp3$/) });
  });

  expect((await admin.send("GET", `/items/${other}`)) as object, "the other lesson was never touched").toMatchObject({ video_source: "youtube" });
  await series.remove();
  await admin.close();
});

test("a film without a sound waits for a yes on a published item, and «شيل» takes only that one", async ({ context }, testInfo) => {
  test.setTimeout(240_000);
  const silent = makeFilm(testInfo.outputPath("ساكت.mp4"), { sound: false });
  const admin = await signedInAdmin();
  const terms = async (path: string) => ((await admin.send("GET", path)) as { data: { id: string }[] }).data[0].id;
  const item = (await admin.send("POST", "/items", {
    title: "مادة تجريبية بفيديو ساكت", recorded_at: "2026-12-14", item_type_id: await terms("/item-types"), category_id: await terms("/categories"),
    video_source: "youtube", youtube_url: FIRST,
  })) as { id: string; slug: string };
  await admin.change("POST", `/items/${item.id}`, "/state", { state: "published" });
  await putFilm(admin, item.id, silent, { asked: true });
  const page = await signInWithSeededSession(context, ADMIN);
  const seen = async () => (await (await page.request.get(`/api/v1/lectures/${encodeURIComponent(item.slug)}`)).json()) as { video: { source: string } | null; audio: object | null };
  const save = () => lessonPanel(page).getByRole("button", { name: "حفظ المادة" }).click();

  await test.step("the visitor sees the old video, the table says why, and the admin looks at the film", async () => {
    expect((await seen()).video).toMatchObject({ source: "youtube" });
    await page.goto("/admin/series?tab=items");
    await expect(page.getByTestId("items-table").getByRole("row").filter({ hasText: "مادة تجريبية بفيديو ساكت" })).toContainText("مرفوع · من غير صوت");
    await page.goto(`/admin/items/${item.id}`);
    await expect(box(page)).toHaveAttribute("data-state", "no_sound");
    await expect(box(page)).toContainText("الفيديو جاهز، بس مفيهوش صوت خالص. الزائر لسه بيشوف فيديو يوتيوب.");
    await box(page).getByRole("button", { name: "شغّل الفيديو" }).click();
    await expect.poll(() => box(page).locator("video").evaluate((video: HTMLVideoElement) => video.currentTime)).toBeGreaterThan(0.2);
    await expectAccessible(page, "a film that waits for a yes");
    expect((await seen()).video).toMatchObject({ source: "youtube" });
  });

  await test.step("«حطّه في الدرس» puts it there at once, and nobody offers to listen", async () => {
    await box(page).getByRole("button", { name: "حطّه في الدرس" }).click();
    await expect(box(page)).toHaveAttribute("data-state", "ready");
    await expect(box(page)).toContainText("الفيديو من غير صوت، فمفيش ملف صوت.");
    expect(await seen()).toMatchObject({ video: { source: "own", sound_is_from_video: false }, audio: null });
  });

  await test.step("«شيل» under another one takes only that one away, and the form is not touched", async () => {
    await putFilm(admin, item.id, makeFilm(testInfo.outputPath("ساكت تاني.mp4"), { sound: false, seconds: 3 }), { asked: true });
    await page.reload();
    await expect(box(page)).toHaveAttribute("data-state", "no_sound");
    await expect(box(page)).toContainText("الزائر لسه بيشوف الفيديو القديم.");
    const before = (await seen()).video;
    await box(page).getByRole("button", { name: "شيل" }).click();
    await question(page).getByRole("button", { name: "إلغاء الفيديو" }).click();
    await expect(box(page)).toHaveAttribute("data-state", "ready");
    await expect(source(page, "فيديو مرفوع")).toBeChecked();
    await lessonPanel(page).getByLabel("العنوان", { exact: true }).fill("مادة تجريبية باسم جديد");
    await save();
    await expect(notice(page)).toHaveText("اتحفظت المادة.");
    await expect(question(page)).toHaveCount(0);
    expect((await seen()).video).toEqual(before);
  });

  await test.step("and back to YouTube from the page of the item", async () => {
    await source(page, "يوتيوب").check();
    await expect(link(page)).toHaveValue(FIRST);
    await save();
    await expect(question(page)).not.toContainText("الصوت المستخرج");
    await question(page).getByRole("button", { name: "رجّعه ليوتيوب" }).click();
    await expect(notice(page)).toHaveText("اتحفظت المادة.");
    expect((await seen()).video).toMatchObject({ source: "youtube" });
  });

  await admin.change("DELETE", `/items/${item.id}`);
  await admin.close();
});
