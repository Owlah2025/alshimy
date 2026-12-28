import fs from "node:fs";
import { tmpdir } from "node:os";
import { basename, join } from "node:path";
import { expect, type BrowserContext, type Page, type TestInfo } from "@playwright/test";
import type { Item, OwnVideo, Series, VideoUpload } from "../../src/lib/api/content";
import type { OwnFilm, PublicItem } from "../../src/lib/api/public-types";
import type { Tracked } from "../../src/lib/api/questions";
import { faultyServices, fullBoard, QUIET_BOARD, showBoard } from "../boards";
import { stillFilm } from "../films";
import { lessonID, LISTENED, NAWAWI } from "../public/pages";
import { ADMIN } from "../session/principals";
import { ADMIN_PAGE_PACE_MS, issueSession, signInWithSeededSession } from "../session/sign-in";
import { openBuilder, openGrading, openStudent, showStudents } from "./exams";
import {
  ACCOUNT_STATES,
  ASK_STATES,
  ATTEMPT_STATES,
  BUILD_STATES,
  CARD_STATES,
  DESK_STATES,
  FILM_STATES,
  GRADE_STATES,
  INBOX_STATES,
  MAINTENANCE,
  opensMenu,
  OWN_STATES,
  SIGN_STATES,
  START_STATES,
  STUDENT_STATES,
  TRACK_STATES,
  type Picture,
} from "./pages";
import { openDesk, openInbox } from "./questions";
import { animationsOver, goInside, writeOver } from "./steps";
import { openAccount, openAttempt, openCard, openSigning, openStart, studentOf, studentPage } from "./students";

/**
 * Shared by the review pictures (screenshots.spec.ts) and the layout baselines (baselines.spec.ts),
 * so both photograph a page in exactly the same state: the clock is fixed, motion is reduced (the
 * project), the stored theme is cleared so the project's colour scheme decides it, and the shot
 * waits for the fonts. Admin pages are opened signed in as the seeded admin, paced to stay inside the
 * API's session limit.
 */
export const FIXED_CLOCK = new Date("2026-12-18T09:00:00+02:00");

/**
 * A bulk-audio route ending in `#files` is photographed with these files chosen, one of each match
 * state (spec 002, US3).
 */
const FILES_SUFFIX = "#files";
const FILES = ["أبي شجاع 01.mp3", "أبي شجاع ٠٤.mp3", "abi-shuja-05.mp3", "abi-shuja-05-new.mp3", "تسجيل بدون رقم.mp3"];

/**
 * An open page asks at once when it is looked at again. The answer comes from here and not from the API, so a picture does
 * not wait for the worker, and no stream of one picture shows in the next.
 */
async function answerAndAsk(page: Page, address: string, json: unknown): Promise<void> {
  await page.route(address, (route) => route.fulfill({ json }));
  await page.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
}

/** As the artboard draws it: begun 14 minutes ago by the server's clock, which is not fixed. */
const youTubeStream = () => ({
  id: "youtube",
  platform: "youtube",
  show_as: "player",
  youtube_id: "testlive001",
  embed_url: null,
  url: "https://www.youtube.com/watch?v=testlive001",
  title: "درس تجريبي مباشر: باب المسح على الخفين",
  started_at: new Date(Date.now() - 14.5 * 60_000).toISOString(),
  viewers: 312,
});

const TELEGRAM_STREAM = {
  id: "telegram",
  platform: "telegram",
  show_as: "card",
  youtube_id: null,
  embed_url: null,
  url: "https://t.me/testchannel",
  title: null,
  started_at: new Date().toISOString(),
  viewers: null,
};

const liveScreen = (on: boolean) => ({
  detection: {
    connected: true,
    channel: { title: "قناة تجريبية" },
    channel_problem: null,
    state: "not_live",
    title: null,
    checked_at: new Date(FIXED_CLOCK.getTime() - 40_000).toISOString(),
    problem: null,
  },
  manual: on
    ? {
        id: "manual",
        platform: "facebook",
        url: "https://www.facebook.com/testpage/videos/1",
        embed_url: null,
        show_as: "player",
        title: "درس تجريبي مباشر",
        started_by: "أدمن تجريبي",
        started_at: new Date(FIXED_CLOCK.getTime() - 12 * 60_000).toISOString(),
        ends_at: new Date(FIXED_CLOCK.getTime() + 348 * 60_000).toISOString(),
      }
    : null,
  shown: null,
  usage: { units: 1820, limit: 10_000, resets_at: FIXED_CLOCK.toISOString() },
});

/** More lessons and lectures without their videos than the daily check hides by itself. */
const UNFOUND = {
  limit: 3,
  lessons: [
    { id: "1", series_title: "سلسلة تجريبية يدوية", number: 2, title: "درس تجريبي 2" },
    { id: "2", series_title: "سلسلة تجريبية يدوية", number: 14, title: "درس تجريبي 14" },
    { id: "3", series_title: null, number: null, title: "محاضرة تجريبية" },
    { id: "4", series_title: null, number: null, title: "موعظة تجريبية" },
  ],
};

const FILM_NAME = "درس تجريبي 4.mp4";
const OWN_FILM: OwnVideo = {
  asset_id: "film",
  filename: FILM_NAME,
  size_bytes: 1_420_000_000,
  duration_sec: 2534,
  url: "https://media.test/master.m3u8",
  sound_url: "https://media.test/sound.mp3",
  levels: ["720", "480"],
  original_deleted_on: null,
  original_goes_on: "2027-01-17",
};
const onItsWay = (status: VideoUpload["status"], rest: Partial<VideoUpload> = {}): Partial<Item> => ({
  video_upload: {
    asset_id: "film",
    filename: FILM_NAME,
    size_bytes: 1_420_000_000,
    status,
    percent: null,
    before: null,
    reason: null,
    retryable: false,
    mine: true,
    resume: null,
    url: null,
    ...rest,
  },
});
const READY_FILM: Partial<Item> = {
  video_source: "r2",
  youtube_url: null,
  previous_youtube_url: "https://www.youtube.com/watch?v=testvid0001",
  own_video: OWN_FILM,
  sound: "video",
  video_duration_sec: 2534,
};

/** What the server would answer about the film of the lesson whose box is photographed (005). */
const FILMS: Record<string, Partial<Item>> = {
  theirs: onItsWay("uploading", { mine: false }),
  checking: onItsWay("checking"),
  soundless: { ...READY_FILM, own_video: { ...OWN_FILM, sound_url: null }, sound: null },
  away: onItsWay("stopped", { resume: { client_request_id: "film", expires_at: "2026-12-25T07:00:00Z" } }),
  waiting: onItsWay("waiting", { before: 3 }),
  preparing: onItsWay("preparing", { percent: 42 }),
  ready: READY_FILM,
  silent: {
    ...onItsWay("no_sound", { url: "https://media.test/master.m3u8" }),
    state: "published",
    video_source: "youtube",
    youtube_url: "https://www.youtube.com/watch?v=testvid0001",
  },
  failed: onItsWay("failed", { reason: "STALLED", retryable: true }),
  cancel: onItsWay("waiting", { before: 0 }),
  replace: READY_FILM,
  back: READY_FILM,
  remove: READY_FILM,
  sound: {
    ...READY_FILM,
    sound: "file",
    audio: { asset_id: "sound", filename: "درس تجريبي 4.mp3", content_type: "audio/mpeg", size_bytes: 12_400_000, duration_sec: 2534, url: null },
  },
};

/** One lesson of the table for each badge. */
const FILM_TABLE: Partial<Item>[] = [
  READY_FILM,
  onItsWay("preparing", { percent: 42 }),
  onItsWay("waiting", { before: 1 }),
  onItsWay("uploading", { mine: false }),
  onItsWay("failed", { reason: "FORMAT" }),
  onItsWay("no_sound"),
];

/** The series inside the answer for a page: its lessons stay those of this run, and only what concerns films is written over. */
function writeFilms(value: unknown, films: (number: number) => Partial<Item>): void {
  if (value === null || typeof value !== "object") return;
  const { lessons } = value as Partial<Series>;
  if (Array.isArray(lessons)) lessons.forEach((lesson, index) => Object.assign(lesson, films(index + 1)));
  else Object.values(value).forEach((inside) => writeFilms(inside, films));
}

/**
 * Opens a series from the list, so that its lessons come to the browser as an answer that a picture can change. The page
 * asks again about films on their way, and gets no answer.
 */
async function openWithFilms(page: Page, path: string, films: (number: number) => Partial<Item>): Promise<void> {
  await page.route("**/api/v1/admin/video-uploads*", (route) => route.abort());
  await writeOver(page, /\/admin\/series\/[^?]+\?.*_rsc=/, ['"lessons":['], (content) => writeFilms(content, films));
  await goInside(page, "/admin/series", path);
  await expect(page.getByTestId("lessons-table")).toBeVisible();
}

/**
 * Three of eight parts arrive and nobody answers for the next three, so the bar stands still at 37%. With `next` a film for
 * that lesson is chosen too, and waits for this one.
 */
async function sendHalfAFilm(page: Page, next?: number): Promise<void> {
  await page.route("**/api/v1/admin/uploads", (route) =>
    route.fulfill({
      status: 201,
      json: { asset_version_id: "film", upload_id: "u", storage_object_key: "k", part_size_bytes: 8 * 1024 ** 2, status: "ACTIVE", parts: [] },
    }),
  );
  await page.route("**/multipart/parts/*", (route) =>
    route.fulfill({ json: { url: `https://storage.test/part?number=${route.request().url().split("/").pop()}` } }),
  );
  await page.route("https://storage.test/**", (route) =>
    Number(new URL(route.request().url()).searchParams.get("number")) <= 3
      ? route.fulfill({ status: 200, headers: { "access-control-allow-origin": "*", "access-control-expose-headers": "etag", etag: '"e"' }, body: "" })
      : undefined,
  );
  const folder = fs.mkdtempSync(join(tmpdir(), "alshimy-picture-"));
  const film = join(folder, FILM_NAME);
  fs.writeFileSync(film, Buffer.from("\0\0\0\x18ftypmp42\0\0\0\0", "latin1"));
  fs.truncateSync(film, 64 * 1024 ** 2);
  try {
    await page.getByTestId("own-video").locator('input[type="file"]').setInputFiles(film);
    // 24 MB go through the test on their way, which takes a slow machine more than five seconds.
    await expect(page.getByTestId("own-video")).toContainText("37%", { timeout: 30_000 });
    if (next) {
      const waiting = join(folder, `درس تجريبي ${next}.mp4`);
      fs.copyFileSync(film, waiting);
      const row = page.getByTestId("lessons-table").getByRole("row").nth(next).getByRole("button");
      await row.click();
      await expect(row).toHaveAttribute("aria-pressed", "true");
      await page.getByRole("radio", { name: "فيديو مرفوع" }).check();
      await page.getByTestId("own-video").locator('input[type="file"]').setInputFiles(waiting);
      await expect(page.getByTestId("own-video")).toContainText("هيترفع بعد");
    }
  } finally {
    fs.rmSync(folder, { recursive: true });
  }
}

const STILL = "https://media.test/still";
const STILL_FILM: OwnFilm = {
  source: "own",
  url: `${STILL}/master.m3u8`,
  levels: [
    { lines: 720, url: `${STILL}/720p.m3u8` },
    { lines: 480, url: `${STILL}/480p.m3u8` },
  ],
  duration_sec: 300,
  sound_is_from_video: true,
};

/** The recording inside the answer for a lesson's page is our film. */
function writeOwnFilm(value: unknown, silent: boolean): void {
  if (value === null || typeof value !== "object") return;
  const recording = value as Partial<{ lesson: object; video: PublicItem["video"]; audio: PublicItem["audio"] }>;
  if (recording.lesson && "video" in recording && "audio" in recording) {
    recording.video = STILL_FILM;
    if (silent) recording.audio = null;
  } else Object.values(value).forEach((inside) => writeOwnFilm(inside, silent));
}

/** Opens a lesson from its series, so that the film can be written into the answer for its page, and brings it into a state. */
async function openOwnFilm(page: Page, path: string, state: (typeof OWN_STATES)[number]): Promise<void> {
  const folder = stillFilm(300);
  const given: string[] = [];
  await page.route(`${STILL}/**`, (route) => {
    if (state === "broken") return route.fulfill({ status: 404, headers: { "access-control-allow-origin": "*" } });
    const file = join(folder, new URL(route.request().url()).pathname.replace("/still/", ""));
    given.push(basename(file));
    return route.fulfill({ path: file, headers: { "access-control-allow-origin": "*" } });
  });
  if (state === "resume") {
    const listened = { [lessonID(2, 3)]: { s: NAWAWI.id, p: 0, d: 0, v: 75, w: 300, film: true, done: false, at: 1 } };
    await page.addInitScript((entry) => window.localStorage.setItem("alshimy.listening.v1", entry), JSON.stringify(listened));
  }
  if (state === "unplayable") {
    await page.addInitScript(() => {
      Object.defineProperty(window, "MediaSource", { value: undefined });
      Object.defineProperty(window, "ManagedMediaSource", { value: undefined });
      HTMLVideoElement.prototype.canPlayType = () => "";
    });
  }
  await writeOver(page, /_rsc=/, ['"video":', '"lesson":'], (content) => writeOwnFilm(content, state === "silent"));
  await goInside(page, path.replace(/\/[^/]+$/, ""), path);
  await expect(page.getByText("مشغّل الموقع")).toBeVisible();
  if (state === "closed") return;
  if (state === "audio") {
    await page.getByRole("tab", { name: "صوت فقط" }).click();
    return expect(page.getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();
  }

  await page.getByRole("button", { name: "شغّل الفيديو" }).click();
  const panel = page.getByTestId("video-panel");
  if (state === "unplayable") return expect(panel).toContainText("المتصفح ده مش بيشغّل الفيديو.");
  if (state === "broken") return expect(panel.getByRole("alert")).toContainText("حاول تاني", { timeout: 60_000 });
  const video = panel.locator("video");
  // All of it stands in the message of a wait that fails.
  const film = async () => ({
    ...(await video.evaluate((element: HTMLVideoElement) => ({
      paused: element.paused,
      seeking: element.seeking,
      hasPicture: element.readyState >= 2,
      canGoOn: element.readyState >= 3,
      at: element.currentTime,
      loaded: Array.from({ length: element.buffered.length }, (_, part) => [element.buffered.start(part), element.buffered.end(part)]),
    }))),
    given: given.slice(-6),
  });
  await expect.poll(() => video.evaluate((element: HTMLVideoElement) => element.currentTime)).toBeGreaterThan(0);
  if (state === "ended") {
    await panel.getByRole("slider", { name: "مكان التشغيل" }).fill("299");
    await expect(page.getByTestId("next-lesson")).toBeVisible({ timeout: 30_000 });
  } else if (state === "playing") {
    // It plays at no speed, so that its second and its picture stand still.
    await video.evaluate((element: HTMLVideoElement) => (element.playbackRate = 0));
    await panel.getByRole("slider", { name: "مكان التشغيل" }).fill("75");
    await expect.poll(film).toEqual(expect.objectContaining({ paused: false, seeking: false, canGoOn: true }));
    await expect(panel.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();
    await expect(panel).toContainText("1:15");
  } else {
    await panel.getByRole("button", { name: "إيقاف مؤقت" }).click();
    if (state !== "resume") await panel.getByRole("slider", { name: "مكان التشغيل" }).fill("75");
    await expect.poll(film).toEqual(expect.objectContaining({ paused: true, seeking: false, hasPicture: true }));
    if (state === "resume") await expect(panel).toContainText("هنكمّل من");
  }
  if (state === "quality") await panel.getByRole("button", { name: "الجودة: تلقائي" }).click();
  // The number in the two turning arrows is laid out anew once its font is there. Without it a few points of it differed.
  await panel.locator("svg text").evaluateAll(async (numbers) => {
    await document.fonts.ready;
    for (const number of numbers as SVGTextElement[]) {
      number.style.display = "none";
      number.getBoundingClientRect();
      number.style.display = "";
    }
  });
  await page.evaluate(() => window.scrollTo(0, 0));
}

function pathOf(route: string): string {
  return route.replace(/#.*$/, "") || "/";
}

export const MAINTENANCE_FILE = join(__dirname, "..", "..", "..", "deploy", "caddy", MAINTENANCE);

/** `home-390-light.png`: the name a picture has in this project. */
export function pictureName(picture: Picture, testInfo: TestInfo): string {
  const viewport = testInfo.project.use.viewport!;
  const theme = testInfo.project.use.colorScheme === "dark" ? "dark" : "light";
  return `${picture.name}-${viewport.width}-${theme}.png`;
}

/** Shows a page that was kept unpainted. */
async function paint(page: Page): Promise<void> {
  await page.evaluate(async () => {
    await document.fonts.ready;
    document.adoptedStyleSheets = [];
  });
}

/**
 * The rows of the sessions list are real: their times are the server's and every admin picture adds
 * one. The picture keeps this device and one other, with fixed times in the same writing.
 */
async function holdOwnSessionsStill(page: Page): Promise<void> {
  await page.getByTestId("own-sessions").evaluate((list) => {
    const rows = Array.from(list.children);
    const here = rows.find((row) => row.textContent?.includes("الجهاز ده"));
    const other = rows.find((row) => row !== here);
    if (!here || !other) throw new Error("The list of sessions does not show this device and another one.");
    const write = (row: Element, times: [string, string]) =>
      row.querySelectorAll("span.block").forEach((line, index) => {
        line.textContent = `${index === 0 ? "دخلت" : "آخر استخدام"} ${times[index]}`;
      });
    write(here, ["18\u200f/12\u200f/2026، 8:10 ص", "18\u200f/12\u200f/2026، 8:58 ص"]);
    write(other, ["18\u200f/12\u200f/2026، 7:40 ص", "18\u200f/12\u200f/2026، 7:52 ص"]);
    list.replaceChildren(here, other);
  });
}

/** What the front page of the data set `youtube` said of these series on the day its pictures were accepted. */
const LAST_LESSONS = [
  ["شرح متن أبي شجاع", "منذ أسبوع"],
  ["سلسلة تجريبية من يوتيوب", "7 يناير"],
] as const;

/**
 * The lessons of that data set have fixed days, because the admin pictures show them. The front page counts from them to today by
 * the server's clock, which is not fixed, so each day it would be another picture. It keeps the words it was accepted with.
 */
async function holdLastLessonsStill(page: Page): Promise<void> {
  for (const [title, day] of LAST_LESSONS) {
    // Hidden, because nothing is painted yet.
    const heading = page.getByRole("heading", { name: title, exact: true, includeHidden: true });
    const row = page.getByRole("listitem", { includeHidden: true }).filter({ has: heading });
    const written = await row.evaluate((element, words) => {
      // One line for a phone and one for a desktop; the page has both and shows one.
      const lines = Array.from(element.querySelectorAll("span")).filter(
        (line) => line.childElementCount === 0 && /آخر درس ./.test(line.textContent ?? ""),
      );
      lines.forEach((line) => {
        line.textContent = (line.textContent ?? "").replace(/آخر درس .*$/, `آخر درس ${words}`);
      });
      return lines.length;
    }, day);
    expect(written, title).toBe(2);
  }
}

/** The private page of an invented question. Its days are the Track artboard's. */
async function openTracked(page: Page, path: string, state: (typeof TRACK_STATES)[number]): Promise<void> {
  const received = {
    code: "Q-7K3M9",
    status: "received",
    received_at: state === "sent" ? FIXED_CLOCK.toISOString() : "2026-12-16T12:00:00Z",
    question: "سؤال تجريبي عن الجمع بين الظهر والعصر لو المسافة قصيرة",
    category: null,
    channel: "telegram",
    telegram: { linked: true, url: null },
    close_reason: null,
    answer: null,
    delivery: null,
  } satisfies Tracked;
  const byEmail = { ...received, channel: "email", telegram: null } satisfies Tracked;
  const lesson = { title: "الحديث الثالث: بني الإسلام على خمس", series: NAWAWI, number: 3, slug: null, at_sec: 760 };
  const answer = { answered_at: "2026-12-17T12:00:00Z", edited_at: null, text: "[نص رد الشيخ]", voice: { duration_sec: 108 }, lesson, lesson_gone: false };
  const shown: Record<typeof state, Tracked | null> = {
    sent: { ...received, telegram: { linked: false, url: "https://t.me/alshimy_example_bot?start=picture" } },
    linked: { ...received, status: "in_progress" },
    answered: { ...received, status: "answered", answer, delivery: { channel: "telegram", state: "sent" } },
    closed: { ...byEmail, status: "closed", close_reason: "unclear" },
    failed: {
      ...byEmail,
      status: "answered",
      answer: { ...answer, edited_at: "2026-12-18T06:00:00Z", voice: null, lesson: null, lesson_gone: true },
      delivery: { channel: "email", state: "failed" },
    },
    unknown: null,
  };
  const question = shown[state];
  await page.route("**/api/v1/question-track", (route) => route.fulfill(question ? { json: question } : { status: 404, json: {} }));
  await page.goto(state === "sent" ? `${path}#left=1` : path, { waitUntil: "networkidle" });
  await expect(page.getByTestId(question ? "track-code" : "unknown-link")).toBeVisible();
}

/** Fills the form of «اسأل الشيخ». No question of a picture is stored: the refusals are answered here. */
async function showAsking(page: Page, state: (typeof ASK_STATES)[number]): Promise<void> {
  const send = page.getByRole("button", { name: "إرسال السؤال" });
  if (state === "wrong") {
    await page.getByRole("textbox", { name: "سؤالك" }).fill("سؤال");
    await send.click();
    await expect(page.getByText("اكتب إيميلك.")).toBeVisible();
    return;
  }
  const refusal = { limit: { code: "QUESTION_LIMIT_EMAIL", limit: 2 }, network: { code: "QUESTION_LIMIT_NETWORK" } }[state as string];
  if (refusal) {
    await page.route("**/api/v1/questions", (route) =>
      route.fulfill({ status: 409, contentType: "application/problem+json", json: { type: "about:blank", title: "Refused", status: 409, ...refusal } }),
    );
  }
  await page.getByRole("textbox", { name: "البريد الإلكتروني" }).fill(state === "slip" ? "name@gmial.com" : "name@example.com");
  await page.getByRole("textbox", { name: "سؤالك" }).fill("سؤال تجريبي عن الجمع بين الصلاتين لو السفر قصير");
  await expect(page.getByTestId("similar-questions").getByRole("link").first()).toBeVisible();
  if (state === "slip") await expect(page.getByRole("button", { name: /تقصد/ })).toBeVisible();
  if (refusal) await send.click();
  if (state === "limit") await expect(page.getByTestId("ask-card")).toBeFocused();
  if (state === "network") await expect(page.getByText(/وصل من الشبكة دي/)).toBeInViewport();
  if (state === "leave") {
    await page.locator('a[href="/"]:visible').first().click();
    await expect(page.getByRole("dialog")).toBeVisible();
    await animationsOver(page);
  }
  await page.mouse.move(0, 0);
}

export async function openForPicture(context: BrowserContext, { route, status = 200 }: Picture): Promise<Page> {
  if (route === MAINTENANCE) {
    const page = await context.newPage();
    await page.setContent(fs.readFileSync(MAINTENANCE_FILE, "utf-8"));
    return page;
  }
  const path = pathOf(route);
  if (path.startsWith("/admin")) await new Promise((resolve) => setTimeout(resolve, ADMIN_PAGE_PACE_MS));
  // «الأجهزة المفتوح عليها حسابك» needs another device to show.
  if (path.endsWith("tab=admins")) issueSession(ADMIN);
  const stateOf = <T extends string>(kind: string, states: readonly T[]) => states.find((state) => route.endsWith(`#${kind}-${state}`));
  const account = stateOf("account", ACCOUNT_STATES);
  const start = stateOf("start", START_STATES);
  const card = stateOf("card", CARD_STATES);
  const attempt = stateOf("attempt", ATTEMPT_STATES);
  const student = studentOf(account ?? start ?? card ?? attempt);
  if (student) await new Promise((resolve) => setTimeout(resolve, ADMIN_PAGE_PACE_MS));
  const page = path.startsWith("/admin") ? await signInWithSeededSession(context, ADMIN) : student ? await studentPage(context, student) : await context.newPage();
  await page.clock.setFixedTime(FIXED_CLOCK);
  // next-themes follows the device unless a choice is stored; store none, so the project's colour
  // scheme decides the theme.
  await page.addInitScript(() => window.localStorage.removeItem("alshimy-theme"));

  if (route.endsWith("#listened")) {
    await page.addInitScript((entries) => entries.forEach(([key, value]) => window.localStorage.setItem(key, value)), LISTENED);
  }

  if (route.endsWith("#asked")) {
    await page.addInitScript(() => {
      window.humanCheckPlan = { asks: true };
    });
  }
  // The box of the check comes after the page and moves what is below it, and two pages get other words than they came with.
  // Painted before and after, the edge of one letter had another shade in 8 of 60 pictures; so nothing is painted until then.
  if (route.endsWith("#asked") || route === "/#promo" || path.endsWith("tab=admins")) {
    await page.addInitScript(() => {
      const unpainted = new CSSStyleSheet();
      unpainted.replaceSync("body { visibility: hidden !important; }");
      document.adoptedStyleSheets = [unpainted];
    });
  }

  if (route.endsWith("#unfound")) await page.route("**/api/v1/admin/youtube/missing", (answer) => answer.fulfill({ json: UNFOUND }));

  const film = FILM_STATES.find((state) => route.endsWith(`#film-${state}`));
  const own = OWN_STATES.find((state) => route.endsWith(`#own-${state}`));
  const track = TRACK_STATES.find((state) => route.endsWith(`#track-${state}`));
  const inbox = INBOX_STATES.find((state) => route.endsWith(`#inbox-${state}`));
  const desk = DESK_STATES.find((state) => route.endsWith(`#desk-${state}`));
  const sign = stateOf("sign", SIGN_STATES);
  const build = stateOf("build", BUILD_STATES);
  const grade = stateOf("grade", GRADE_STATES);
  const known = stateOf("student", STUDENT_STATES);
  if (path.endsWith("tab=students")) await showStudents(page);
  if (sign) await openSigning(page, path, sign, FIXED_CLOCK);
  else if (account) await openAccount(page, path, account, student!, holdOwnSessionsStill);
  else if (start) await openStart(page, path, start);
  else if (card) await openCard(page, path, card);
  else if (attempt) await openAttempt(page, path, attempt);
  else if (build) await openBuilder(page, path, build);
  else if (grade) await openGrading(page, path, grade);
  else if (known) await openStudent(page, path, known);
  else if (route.endsWith("#films")) await openWithFilms(page, path, (number) => FILM_TABLE[number - 1] ?? {});
  else if (own) {
    await openOwnFilm(page, path, own);
    await animationsOver(page);
    await page.mouse.move(0, 0);
  } else if (track) await openTracked(page, path, track);
  else if (inbox) await openInbox(page, path, inbox);
  else if (desk) await openDesk(page, path, desk, FIXED_CLOCK);
  else if (film) await openWithFilms(page, path, (number) => (number === 4 ? (FILMS[film] ?? {}) : {}));
  else {
    const response = await page.goto(path, { waitUntil: "networkidle" });
    expect(response?.status(), route).toBe(status);
  }
  if (path === "/admin") {
    const full = fullBoard(FIXED_CLOCK);
    const day = route.endsWith("#full") ? full : route.endsWith("#faults") ? { ...full, services: faultyServices(FIXED_CLOCK) } : QUIET_BOARD;
    await showBoard(page, day);
  }
  if (opensMenu(route)) {
    const admin = path.startsWith("/admin");
    await page.getByTestId(admin ? "admin-menu-button" : "menu-button").click();
    const drawer = page.getByTestId(admin ? "admin-menu" : "menu-drawer");
    await expect(drawer).toBeVisible();
    // The pointer leaves the menu button's spot too, which is now an empty part of the drawer.
    await animationsOver(page);
    await page.mouse.move(195, 720);
  }
  if (route.endsWith("#asked")) {
    const box = page.getByTestId("human-check").getByRole("button", { includeHidden: true });
    await box.waitFor({ state: "attached" });
    await paint(page);
    await expect(box).toBeVisible();
  }
  if (route.endsWith("#audio")) {
    await page.getByRole("tab", { name: "صوت فقط" }).click();
    await expect(page.getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();
  }
  if (route.endsWith("#ended")) {
    await page.getByRole("tab", { name: "صوت فقط" }).click();
    await page.getByRole("button", { name: "تشغيل", exact: true }).click();
    await expect(page.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();
    await page.getByRole("slider", { name: "مكان التشغيل" }).fill("2534");
    await expect(page.getByTestId("next-lesson")).toBeVisible();
    await page.evaluate(() => window.scrollTo(0, 0));
    await page.mouse.move(0, 0);
  }
  if (route.endsWith("#share")) {
    await page.getByRole("button", { name: "مشاركة", exact: true }).click();
    await expect(page.getByTestId("share-menu")).toBeVisible();
  }
  if (route.endsWith("#cancelled")) {
    await page.getByRole("button", { name: "تعديل شرح متن أبي شجاع (الخميس)" }).click();
    await expect(page.getByTestId("schedule-form")).toBeVisible();
  }
  if (route.endsWith("#preview") || route.endsWith("#done")) {
    await page.getByLabel("رابط الـplaylist").fill("https://www.youtube.com/playlist?list=PLtestmain0001");
    await page.getByRole("button", { name: "اعرض الفيديوهات" }).click();
    await expect(page.getByTestId("playlist-table").getByRole("row")).toHaveCount(11);
  }
  if (route.endsWith("#done")) {
    // Answered here and not by the API: a series that is really made would show in the pictures after this one.
    await page.route("**/api/v1/admin/youtube/series-imports", (answer) =>
      answer.fulfill({
        status: 201,
        json: { series: { id: "import", sync_enabled: true }, imported: 24, left_out: 2, without_description: [4, 9, 12] },
      }),
    );
    await page.getByLabel("العلم").selectOption({ label: "فقه" });
    await page.getByRole("button", { name: "استورد 24 درس" }).click();
    await expect(page.getByTestId("playlist-done")).toBeFocused();
  }
  if (route.endsWith("#youtube")) {
    await page.getByRole("button", { name: "بيانات السلسلة" }).click();
    const block = page.getByTestId("series-youtube");
    await block.getByText("فيديوهات من غير دروس (2)").click();
    await block.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await page.mouse.move(0, 0);
  }
  if (route.endsWith("#link")) {
    await page.getByLabel("رابط الفيديو").fill("https://youtu.be/testvid0019");
    await expect(page.getByTestId("link-check")).toContainText("قفل تشغيله");
    await page.getByLabel("رابط الفيديو").evaluate((element) => element.scrollIntoView({ block: "center" }));
    await page.mouse.move(0, 0);
  }
  if (sign || account || start || card || attempt || build || grade || known) await page.mouse.move(0, 0);
  const asking = ASK_STATES.find((state) => route.endsWith(`#ask-${state}`));
  if (asking) await showAsking(page, asking);
  if (route.endsWith("#missing") || route.endsWith("#unfound")) {
    await page.getByTestId("missing-videos").getByText("اعرض الدروس (").click();
    await page.mouse.move(0, 0);
  }
  if (film) {
    // A new lesson has no box yet, only a sentence.
    const box = film === "new" ? page.getByText("احفظ الدرس الأول، وبعدها ارفع الفيديو.") : page.getByTestId("own-video");
    if (film === "new") await page.getByRole("button", { name: "إضافة درس" }).click();
    await page.getByRole("radio", { name: "فيديو مرفوع" }).check();
    if (film === "sending" || film === "stopped") await sendHalfAFilm(page);
    if (film === "queued") await sendHalfAFilm(page, 3);
    if (film === "stopped") {
      await box.getByRole("button", { name: "وقّف" }).click();
      await expect(box).toContainText("الرفع واقف عند");
    }
    if (film === "cancel") {
      await box.getByRole("button", { name: "شيل" }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
    }
    if (film === "replace") await box.getByRole("button", { name: "استبدال" }).click();
    if (film === "back") {
      await page.getByRole("radio", { name: "يوتيوب" }).check();
      // Half a second later the server says whether the video plays, and the line under its address changes.
      await expect(page.getByTestId("link-check")).toContainText("التضمين متاح");
    }
    if (film === "remove") await box.getByRole("button", { name: "شيل" }).click();
    if (film === "back" || film === "remove") await page.getByRole("button", { name: "حفظ الدرس" }).click();
    if (film === "sound") {
      await page.getByTestId("lesson-audio").getByRole("button", { name: "شيل" }).click();
      await expect(page.getByTestId("lesson-audio")).toContainText("رجع الصوت المستخرج من الفيديو.");
    }
    if (["cancel", "replace", "back", "remove"].includes(film)) await expect(page.getByRole("dialog")).toBeVisible();
    await animationsOver(page);
    // With another source chosen the box is gone.
    const middle = film === "back" || film === "remove" ? page.getByTestId("lesson-panel") : box;
    await middle.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await page.mouse.move(0, 0);
  }
  if (route.startsWith("/#live")) {
    await answerAndAsk(page, "**/api/v1/live", { live: route.endsWith("-card") ? TELEGRAM_STREAM : youTubeStream() });
    await expect(page.getByTestId("live-badge")).toBeVisible();
  }
  if (route === "/#promo") {
    await holdLastLessonsStill(page);
    await paint(page);
  }
  if (path === "/admin/live") {
    await answerAndAsk(page, "**/api/v1/admin/live", liveScreen(route.endsWith("#on")));
    await expect(page.getByTestId("live-usage")).toContainText("1,820");
    if (route.endsWith("#promo")) {
      await page.getByRole("button", { name: "تعديل إعلان تجريبي عن درس جديد" }).click();
      await expect(page.getByTestId("promo-form")).toBeVisible();
      await page.getByTestId("promo-form").evaluate((element) => element.scrollIntoView({ block: "center" }));
      await page.mouse.move(0, 0);
    }
  }
  if (route.endsWith(FILES_SUFFIX)) {
    const files = FILES.map((name) => ({ name, mimeType: "audio/mpeg", buffer: Buffer.alloc(1_500_000) }));
    await page.getByTestId("drop-zone").locator('input[type="file"]').setInputFiles(files);
    await expect(page.getByTestId("bulk-table").getByRole("row")).toHaveCount(FILES.length + 1);
  }
  if (path.endsWith("tab=admins")) {
    await holdOwnSessionsStill(page);
    await paint(page);
  }
  if (route.endsWith("#own-sessions")) {
    await page.getByRole("button", { name: "خروج من كل الأجهزة" }).scrollIntoViewIfNeeded();
  }
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  // Without it the site scrolls smoothly, and a picture shows the place it had reached.
  expect(await page.evaluate(() => window.matchMedia("(prefers-reduced-motion: reduce)").matches), "motion is reduced").toBe(true);
  return page;
}
