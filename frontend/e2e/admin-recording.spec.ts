import AxeBuilder from "@axe-core/playwright";
import { execFileSync } from "child_process";
import fs from "fs";
import path from "path";
import type { BrowserContext, Page } from "@playwright/test";
import { signedInAdmin } from "./public/admin-api";
import { askAs, moveQuestion } from "./questions";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { expect, test } from "./test";

/**
 * 006, US4 — an answer with the voice (D14, FR-018, FR-019, FR-022). Chromium's own invented microphone beeps once a second
 * and is always allowed, except by the page's own header, which says here what the server says.
 */
test.describe.configure({ mode: "serial" });
test.use({ viewport: { width: 390, height: 844 }, launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"] } });

const caddyfile = fs.readFileSync(path.join(__dirname, "../../deploy/caddy/Caddyfile"), "utf-8");
const POLICY = /^\s*Permissions-Policy "(.+)"$/m.exec(caddyfile)?.[1] ?? "";

const recorder = (page: Page) => page.getByTestId("recorder");
const record = (page: Page) => recorder(page).getByRole("button", { name: "سجّل صوت" });
const stop = (page: Page) => recorder(page).getByRole("button", { name: /^إيقاف · / });
const row = (page: Page) => page.getByTestId("recording");
const send = (page: Page) => page.getByRole("button", { name: "إرسال الرد" });
const ready = (page: Page) => recorder(page).getByText("جاهز", { exact: true });
const saved = (page: Page) => expect(page.getByTestId("draft-state")).toHaveText("اتحفظ");

async function expectAccessible(page: Page, label: string) {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    const { violations } = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"]).analyze();
    expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`), `${label}, ${colorScheme}`).toEqual([]);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), `${label}: too wide`).toBeLessThanOrEqual(0);
}

const codes: string[] = [];
async function asked(who: string) {
  const { code, track } = await askAs(`${who}@example.com`, "سؤال تجريبي للرد بالصوت");
  codes.push(code);
  const admin = await signedInAdmin();
  const [{ id }] = (await admin.send("POST", "/questions/search", { q: code, category: null, page: 1 })).data as { id: string }[];
  await admin.close();
  return { id, page: `/admin/questions/${id}`, track: `/ask/track/${track}` };
}

/** Signs in on pages that carry the server's word about the microphone. */
async function signIn(context: BrowserContext, policy = POLICY) {
  await context.route(/\/admin(\/|\?|$)/, async (route) => {
    if (route.request().resourceType() !== "document") return route.fallback();
    const response = await route.fetch();
    await route.fulfill({ response, headers: { ...response.headers(), "permissions-policy": policy } });
  });
  // Chromium does not know where a page came from that a test hands it, and asks before it may talk to this machine.
  await context.grantPermissions(["local-network-access"]);
  return signInWithSeededSession(context, ADMIN);
}

async function speak(page: Page, seconds: number) {
  await record(page).click();
  await expect(stop(page)).toContainText(`0:0${seconds}`);
}

/** Presses play and waits until something of it was heard. */
async function hear(page: Page) {
  const audio = page.locator("audio").first();
  await page.getByRole("button", { name: /^(اسمع التسجيل|تشغيل)$/ }).first().click();
  await expect.poll(() => audio.evaluate((element: HTMLAudioElement) => element.currentTime)).toBeGreaterThan(0.3);
}

/** What this browser is told about the page, as a phone that is locked tells it. */
const hide = (page: Page, hidden: boolean) =>
  page.evaluate((state) => {
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state });
    document.dispatchEvent(new Event("visibilitychange"));
  }, hidden ? "hidden" : "visible");

/** A file as a phone's recorder makes it. */
function made(name: string, source: string): string {
  const file = test.info().outputPath(name);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  execFileSync("ffmpeg", ["-hide_banner", "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", source, "-t", "3", "-c:a", "aac", "-f", "ipod", file]);
  return file;
}
const chosen = (page: Page, file: string) => recorder(page).locator("input[type=file]").setInputFiles(file);

/** Removes the recording that is there. */
async function takeAway(page: Page) {
  await row(page).getByRole("button", { name: "شيله" }).click();
  await page.getByTestId("ask-recording").getByRole("button", { name: "شيله" }).click();
  await expect(record(page)).toBeFocused();
}

let before: Record<string, unknown> = {};
/** One question for all that is not sent: a network has twenty a day, and the other specs of the panel ask too. */
let kept: Awaited<ReturnType<typeof asked>>;
test.beforeAll(async () => {
  const admin = await signedInAdmin();
  before = await admin.setSettings({ question_intake_open: true, question_daily_limit: 2 });
  await admin.close();
  kept = await asked("not-sent");
});
test.afterAll(async () => {
  for (const code of codes.splice(0)) moveQuestion(code, "deleted");
  const admin = await signedInAdmin();
  await admin.setSettings(before);
  await admin.close();
});

test("an answer is spoken, heard, sent, and heard behind the private link", async ({ context }) => {
  const question = await asked("spoken");
  const page = await signIn(context);
  await page.goto(question.page);
  await speak(page, 2);
  await expect.poll(() => page.getByTestId("level").locator("div").evaluate((bar) => bar.clientWidth)).toBeGreaterThan(0);
  await expect(send(page)).toBeDisabled();
  await expect(page.getByText("استنى لحد ما التسجيل يبقى «جاهز».")).toBeVisible();
  await expectAccessible(page, "while it records");
  await stop(page).click();
  await expect(row(page)).toBeVisible();
  await expect(row(page).getByRole("button", { name: "اسمع التسجيل" })).toBeFocused();
  await hear(page);
  await expect(ready(page)).toBeVisible();
  await saved(page);
  await expectAccessible(page, "a recording that is ready");

  // Another day: the draft still has it, and gives it from the server.
  await page.reload();
  await expect(row(page)).toContainText(/تسجيل صوتي · 0:0\d/);
  await hear(page);
  const visitor = await context.newPage();
  await visitor.goto(question.track);
  await expect(visitor.getByTestId("answer")).toHaveCount(0);

  await send(page).click();
  await expect(page.getByTestId("sent")).toBeVisible();
  await hear(page);
  await visitor.reload();
  await hear(visitor);
});

test("«إعادة» asks first, and the new recording takes the place of the old one", async ({ context }) => {
  const page = await signIn(context);
  await page.goto(kept.page);
  await speak(page, 1);
  await stop(page).click();
  await expect(ready(page)).toBeVisible();
  await row(page).getByRole("button", { name: "إعادة" }).click();
  const dialog = page.getByTestId("ask-recording");
  await dialog.getByRole("button", { name: "إلغاء" }).click();
  await expect(row(page)).toBeVisible();
  await row(page).getByRole("button", { name: "إعادة" }).click();
  await dialog.getByRole("button", { name: "سجّل من الأول" }).click();
  await expect(stop(page)).toContainText("0:04");
  await stop(page).click();
  await expect(ready(page)).toBeVisible();
  await expect(row(page)).toContainText(/تسجيل صوتي · 0:0[45]/);
  await saved(page);

  await takeAway(page);
  await saved(page);
  await send(page).click();
  await expect(page.getByText("اكتب الرد أو سجّله أو اربطه بدرس الأول.")).toBeVisible();
});

test("a recording that breaks off is kept, and is not sent by itself", async ({ context }) => {
  const page = await signIn(context);
  await page.goto(kept.page);
  await speak(page, 3);
  await hide(page, true);
  await expect(page.getByText(/^التسجيل وقف عند 0:0[3-7]\. اللي اتسجل محفوظ\.$/)).toBeVisible();
  await hide(page, false);
  await expect(ready(page)).toBeVisible();
  await hear(page);
  await expect(page.getByTestId("question")).not.toHaveAttribute("data-status", "answered");
  await saved(page);
  await takeAway(page);
  await saved(page);
});

test("the header that the server had before would have refused every recording", async ({ context }) => {
  expect(POLICY).toContain("microphone=(self)");
  const page = await signIn(context, POLICY.replace("microphone=(self)", "microphone=()"));
  await page.goto(kept.page);
  await record(page).click();
  await expect(page.getByText("المتصفح مانع المايك. اسمح بيه من إعدادات الموقع، أو اختار ملف.")).toBeVisible();
});

test("a line that is cut goes on by itself or with a press, and leaving asks first", async ({ context }) => {
  const page = await signIn(context);
  await page.clock.install();
  await page.goto(kept.page);
  const parts = (url: URL) => url.searchParams.has("partNumber");
  await context.route(parts, (route) => route.abort("internetdisconnected"));
  await speak(page, 2);
  await stop(page).click();
  await expect(page.getByText(/^بيترفع · \d+%$/)).toBeVisible();
  await expect(send(page)).toBeDisabled();
  await page.getByRole("link", { name: "الأسئلة", exact: true }).first().click();
  const leaving = page.getByRole("dialog", { name: "تسيب التسجيل؟" });
  await leaving.getByRole("button", { name: "استنى" }).click();
  await expect(leaving).toHaveCount(0);

  const cut = page.getByText("الرفع وقف.");
  for (let minute = 0; minute < 12 && !(await cut.isVisible()); minute += 1) {
    await page.clock.fastForward(61_000);
    await page.waitForTimeout(300);
  }
  await expect(cut).toBeVisible();
  await expect(send(page)).toBeDisabled();
  await expectAccessible(page, "an upload that stopped");
  await context.unroute(parts);
  await recorder(page).getByRole("button", { name: "كمّل" }).click();
  await expect(ready(page)).toBeVisible();
  await expect(send(page)).toBeEnabled();
});

test("a voice memo is chosen, and a file without a sound is refused", async ({ context }) => {
  const question = await asked("chosen");
  const page = await signIn(context);
  await page.addInitScript(() => {
    navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("Permission denied", "NotAllowedError"));
  });
  await page.goto(question.page);
  await record(page).click();
  await expect(page.getByText("المتصفح مانع المايك. اسمح بيه من إعدادات الموقع، أو اختار ملف.")).toBeVisible();
  await expectAccessible(page, "a microphone that was refused");

  await chosen(page, made("silent.m4a", "anullsrc=channel_layout=mono:sample_rate=44100"));
  await expect(page.getByText("التسجيل مفيهوش صوت. اتأكد من المايك وسجّل تاني.")).toBeVisible();
  await expect(page.getByText("التسجيل ده مش هيتبعت. سجّله تاني أو شيله.")).toBeVisible();
  await expect(send(page)).toBeDisabled();
  // It can only go, so nobody is asked.
  await row(page).getByRole("button", { name: "شيله" }).click();
  await expect(row(page)).toHaveCount(0);

  await chosen(page, made("memo.m4a", "sine=frequency=440"));
  await expect(ready(page)).toBeVisible();
  await expect(row(page)).toContainText("تسجيل صوتي · 0:03");
  await saved(page);
  await hear(page);
  await send(page).click();
  await expect(page.getByTestId("sent")).toBeVisible();
});

test("a recording of a correction belongs to the answer only after «عدّل»", async ({ context }) => {
  const question = await asked("corrected-voice");
  const page = await signIn(context);
  await page.goto(question.page);
  await page.getByRole("textbox", { name: "الرد المكتوب" }).fill("[نص رد الشيخ]");
  await send(page).click();
  await expect(page.getByTestId("sent")).toBeVisible();
  await page.getByRole("button", { name: "تعديل الرد" }).click();
  await speak(page, 1);
  await expect(page.getByRole("button", { name: "عدّل", exact: true })).toBeDisabled();
  await stop(page).click();
  await expect(ready(page)).toBeVisible();
  const visitor = await context.newPage();
  await visitor.goto(question.track);
  await expect(visitor.getByTestId("answer")).toContainText("[نص رد الشيخ]");
  await expect(visitor.getByTestId("answer-player")).toHaveCount(0);
  await page.getByRole("button", { name: "عدّل", exact: true }).click();
  await expect(page.getByTestId("notice")).toHaveText("الرد اتعدّل.");
  await hear(page);
  await visitor.reload();
  await hear(visitor);
});
