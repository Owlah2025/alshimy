import { expect, type Page, type Route } from "@playwright/test";
import type { Delivery, Finding, Inbox, InboxTab, Question, QuestionRow, StoredAnswer } from "../../src/lib/api/admin-questions";
import { NAWAWI, SEEDED_QUESTION_ID } from "../public/pages";
import type { DESK_STATES, INBOX_STATES } from "./pages";
import { animationsOver, goInside, writeOver } from "./steps";

/**
 * «الأسئلة» of the panel for the pictures (006, D12 to D16). Every question, name and answer here is invented and stands only
 * in the answers that the browser gets: nothing is stored, no email goes out and no microphone is asked for.
 */

const ME = "أدمن تجريبي";
const OTHER = "قارئ تجريبي";

const askedRow = (excerpt: string, received_at: string, rest: Partial<QuestionRow> = {}): QuestionRow => ({
  id: `question-${received_at}`,
  version: 1,
  code: "Q-7K3M9",
  excerpt,
  category: null,
  received_at,
  status: "received",
  channel: "email",
  telegram_linked: false,
  drafting: null,
  voice: false,
  visibility: null,
  published: false,
  delivery: null,
  close_reason: null,
  ...rest,
});
const FIQH = { id: "fiqh", name: "فقه" };
const AQEEDAH = { id: "aqeedah", name: "عقيدة" };
const connected = { channel: "telegram", telegram_linked: true } as const;
const arrived = (channel: Delivery["channel"]) => ({ delivery: { channel, status: "sent", reason: null } }) as const;

const ROWS: Record<InboxTab, QuestionRow[]> = {
  new: [
    askedRow("سؤال تجريبي عن الجمع بين الظهر والعصر لو المسافة قصيرة، وإحنا بنسافر كل أسبوع لنفس المكان وبنرجع في نفس اليوم", "2026-12-14T08:00:00Z", {
      category: FIQH,
      ...connected,
    }),
    askedRow("سؤال تجريبي عن معنى كلمة في درس التوحيد", "2026-12-15T10:00:00Z", { category: AQEEDAH }),
    askedRow("سؤال تجريبي عن زكاة المال", "2026-12-17T06:00:00Z", { category: FIQH, channel: "telegram" }),
    askedRow("سؤال تجريبي قصير", "2026-12-18T03:00:00Z"),
    askedRow("سؤال تجريبي عن ترتيب دروس شرح الأربعين", "2026-12-18T06:48:00Z", connected),
  ],
  drafts: [
    askedRow("سؤال تجريبي عن قضاء الصلوات الفائتة", "2026-12-13T09:00:00Z", {
      status: "in_progress",
      category: FIQH,
      drafting: { name: OTHER, since: "2026-12-18T06:35:00Z", self: false },
    }),
    askedRow("سؤال تجريبي عن صيام المسافر", "2026-12-16T09:00:00Z", {
      status: "in_progress",
      ...connected,
      drafting: { name: ME, since: "2026-12-17T19:00:00Z", self: true },
    }),
  ],
  answered: [
    askedRow("سؤال تجريبي عن وقت صلاة الوتر", "2026-12-16T15:00:00Z", { status: "answered", category: FIQH, visibility: "publishable", ...connected, ...arrived("telegram") }),
    askedRow("سؤال تجريبي عن سماع الدروس في الطريق", "2026-12-15T15:00:00Z", {
      status: "answered",
      visibility: "private",
      delivery: { channel: "email", status: "failed", reason: "email_refused" },
    }),
    askedRow("سؤال تجريبي عن فضل سورة الكهف", "2026-12-12T15:00:00Z", { status: "answered", visibility: "publishable", published: true, ...arrived("email") }),
  ],
  closed: [
    askedRow("سؤال تجريبي مكرر عن صلاة المسافر", "2026-12-16T11:00:00Z", { status: "closed", category: FIQH, close_reason: "duplicate" }),
    askedRow("سؤال تجريبي عن حاجة تانية خالص", "2026-12-11T11:00:00Z", { status: "closed", close_reason: "out_of_scope", ...connected }),
  ],
  to_publish: [
    askedRow("سؤال تجريبي عن وقت صلاة الوتر", "2026-12-16T15:00:00Z", { status: "answered", category: FIQH, visibility: "publishable", ...connected, ...arrived("telegram") }),
    askedRow("سؤال تجريبي عن أدب طالب العلم", "2026-12-14T15:00:00Z", { status: "answered", visibility: "publishable", ...arrived("email") }),
  ],
  published: [askedRow("سؤال تجريبي عن فضل سورة الكهف", "2026-12-12T15:00:00Z", { status: "answered", visibility: "publishable", published: true, ...arrived("email") })],
};
const COUNTS: Inbox["counts"] = { new: 5, drafts: 2, answered: 3, closed: 2, to_publish: 2, published: 1 };

const inboxOf = (rows: QuestionRow[]): Inbox => ({ data: rows, total: rows.length, page: 1, page_size: 20, counts: COUNTS });

/** The list inside the answer for the page, and the numbers beside its tabs. */
function writeInbox(value: unknown, tab: InboxTab): void {
  if (value === null || typeof value !== "object") return;
  const { page_size: list, href } = value as { page_size?: number; href?: string };
  if (list !== undefined) return void Object.assign(value, inboxOf(ROWS[tab]));
  if (href?.startsWith("/admin/questions") && "count" in value) {
    value.count = COUNTS[(new URL(href, "http://panel.test").searchParams.get("tab") ?? "new") as InboxTab];
  }
  Object.values(value).forEach((inside) => writeInbox(inside, tab));
}

/** The number beside «الأسئلة» in the sidebar. */
async function showWaiting(page: Page): Promise<void> {
  await page.route("**/api/v1/admin/attention", (route) => route.fulfill({ json: { questions: COUNTS.new, to_publish: 2, failed_deliveries: 1, lessons: 0 } }));
}

export async function openInbox(page: Page, path: string, state: (typeof INBOX_STATES)[number]): Promise<void> {
  const tab = (Object.keys(ROWS) as InboxTab[]).find((name) => name === state) ?? "new";
  await showWaiting(page);
  await writeOver(page, /\/admin\/questions(\?|$).*_rsc=/, [], (content) => writeInbox(content, tab));
  await goInside(page, "/admin/series", path);
  const lines = page.getByTestId("question-line");
  await expect(lines).toHaveCount(ROWS[tab].length);

  if (state === "choose" || state === "close") {
    await page.getByRole("button", { name: "اختار", exact: true }).click();
    await lines.nth(1).getByRole("checkbox").check();
    await lines.nth(3).getByRole("checkbox").check();
  }
  if (state === "close") {
    await page.getByRole("button", { name: "قفل سؤالين" }).click();
    await page.getByRole("dialog").getByRole("radio", { name: "مش واضح كفاية" }).check();
  }
  if (state === "found") {
    const { new: fresh, drafts, answered, closed } = ROWS;
    await page.route("**/api/v1/admin/questions/search", (route) => route.fulfill({ json: inboxOf([fresh[0], drafts[1], answered[0], closed[0]]) }));
    await page.getByRole("searchbox").fill("صلاة");
    await page.getByRole("searchbox").press("Enter");
    await expect(lines).toHaveCount(4);
  }
  await animationsOver(page);
  await page.mouse.move(0, 0);
}

const ANSWER: StoredAnswer = {
  text: "[نص رد الشيخ]",
  voice: null,
  lesson: null,
  visibility: "publishable",
  sent_at: null,
  sent_by: null,
  edited_at: null,
};
const LESSON: StoredAnswer["lesson"] = {
  item_id: "lesson",
  title: "الحديث الثالث: بني الإسلام على خمس",
  series: { title: NAWAWI.title, slug: NAWAWI.slug },
  number: 3,
  slug: null,
  at_sec: 760,
  public: true,
};
const VOICE = { id: "voice", duration_sec: 108 };
const SENT: StoredAnswer = { ...ANSWER, voice: VOICE, lesson: LESSON, sent_at: "2026-12-17T12:00:00Z", sent_by: ME };
const TITLE = "سؤال تجريبي عن الجمع بين الصلاتين في السفر القصير";

const sending = (rest: Partial<Delivery>): Delivery => ({
  channel: "email",
  status: "sent",
  reason: null,
  created_at: "2026-12-17T12:00:00Z",
  sent_at: "2026-12-17T12:01:00Z",
  next_attempt_at: null,
  ...rest,
});

/** Its version is not the seeded question's, so the open page takes this one in its place. */
const ASKED: Question = {
  id: SEEDED_QUESTION_ID,
  version: 900,
  code: "Q-SEED4",
  category: null,
  received_at: "2026-12-16T05:00:00Z",
  status: "received",
  channel: "email",
  telegram_linked: false,
  drafting: null,
  published: false,
  close_reason: null,
  question: "سؤال تجريبي عن الجمع بين الظهر والعصر لو المسافة قصيرة، وإحنا بنسافر كل أسبوع لنفس المكان وبنرجع في نفس اليوم",
  name: "سائل تجريبي",
  personal_deleted: false,
  answer: null,
  publication: null,
  deliveries: [],
};
const DRAFTED: Question = {
  ...ASKED,
  status: "in_progress",
  drafting: { name: OTHER, since: "2026-12-18T06:35:00Z", self: false },
  answer: { ...ANSWER, voice: VOICE, lesson: LESSON },
};
const ANSWERED: Question = { ...ASKED, status: "answered", answer: SENT, deliveries: [sending({})] };
const LIVE: Question = {
  ...ANSWERED,
  published: true,
  publication: { number: 12, title: TITLE, body: "", published_at: "2026-12-17T16:00:00Z", published_by: ME, featured: true },
};
/** A place in each part of what would be published. */
const FOUND: Finding[] = [
  { where: "title", kind: "name", text: "سائل" },
  { where: "body", kind: "phone", text: "01000000000" },
  { where: "answer", kind: "email", text: "name@example.com" },
];

/** The question that the page finds in each state, before anything is pressed. */
const BEFORE: Partial<Record<(typeof DESK_STATES)[number], Question>> = {
  draft: DRAFTED,
  failed: {
    ...ANSWERED,
    channel: "telegram",
    telegram_linked: true,
    deliveries: [
      sending({ status: "failed", reason: "email_refused", sent_at: null }),
      sending({ channel: "telegram", status: "failed", reason: "chat_gone", sent_at: null }),
    ],
  },
  correction: ANSWERED,
  closed: { ...ASKED, status: "closed", close_reason: "unclear" },
  publish: ANSWERED,
  findings: { ...ANSWERED, answer: { ...SENT, text: `${SENT.text} name@example.com` } },
  forgotten: { ...ANSWERED, name: null, personal_deleted: true },
  published: LIVE,
};

const refuse = (route: Route, status: number, rest: object) =>
  route.fulfill({ status, contentType: "application/problem+json", json: { type: "about:blank", title: "Refused", status, ...rest } });

/**
 * A microphone that is always as loud, or that nobody allowed, and a recorder that hands over a piece only when it is told to.
 * So a recording is as long as the page's clock says, on a slow machine too.
 */
function inventMicrophone(allowed: boolean): void {
  class InventedRecorder extends EventTarget {
    static isTypeSupported = () => true;
    state = "inactive";
    start() {
      this.state = "recording";
      (window as unknown as { speak: () => void }).speak = () =>
        this.dispatchEvent(Object.assign(new Event("dataavailable"), { data: new Blob(["sound"]) }));
    }
    stop() {
      this.state = "inactive";
      this.dispatchEvent(new Event("stop"));
    }
  }
  Object.defineProperty(window, "MediaRecorder", { value: InventedRecorder });
  AnalyserNode.prototype.getFloatTimeDomainData = (samples) => void samples.fill(0.1);
  Object.defineProperty(navigator.mediaDevices, "getUserMedia", {
    value: async () => {
      if (!allowed) throw new DOMException("", "NotAllowedError");
      return new AudioContext().createMediaStreamDestination().stream;
    },
  });
  // A phone that cannot keep its screen on, so the page asks for it.
  Object.defineProperty(navigator, "wakeLock", { value: undefined });
}

/** Speaks for so many seconds. The recorder gives up after three seconds without a piece. */
async function speakFor(page: Page, seconds: number, from: Date): Promise<void> {
  await page.getByRole("button", { name: "سجّل صوت" }).click();
  await expect(page.getByRole("button", { name: /^إيقاف · 0:00$/ })).toBeVisible();
  for (let at = Math.min(2, seconds); ; at = Math.min(at + 2, seconds)) {
    await page.clock.setFixedTime(new Date(from.getTime() + at * 1_000));
    await page.evaluate(() => (window as unknown as { speak: () => void }).speak());
    if (at === seconds) break;
  }
  await expect(page.getByRole("button", { name: `إيقاف · 0:${String(seconds).padStart(2, "0")}` })).toBeVisible();
}

const PART = 1024 ** 2;

/** Where a recording goes: `arriving` parts reach the storage, and then the server says this of the file. */
async function takeRecordings(page: Page, { arriving = Infinity, lost = false, status = {} }: { arriving?: number; lost?: boolean; status?: object }): Promise<void> {
  const parts = new Map<number, number>();
  const ticket = () => ({
    asset_version_id: VOICE.id,
    upload_id: "u",
    storage_object_key: "k",
    part_size_bytes: PART,
    status: "ACTIVE",
    parts: lost ? [] : [...parts].map(([part_number, size_bytes]) => ({ part_number, size_bytes, etag: '"e"' })),
  });
  await page.route("**/api/v1/admin/uploads", (route) => route.fulfill({ status: 201, json: ticket() }));
  await page.route("**/api/v1/admin/uploads/voice/multipart", (route) => route.fulfill({ json: ticket() }));
  await page.route("**/multipart/parts/*", (route) =>
    route.fulfill({ json: { url: `https://storage.test/part?number=${route.request().url().split("/").pop()}` } }),
  );
  await page.route("https://storage.test/**", (route) => {
    const number = Number(new URL(route.request().url()).searchParams.get("number"));
    // Nobody answers for the others, so the bar stands still.
    if (number > arriving) return;
    parts.set(number, route.request().postDataBuffer()?.length ?? 0);
    return route.fulfill({ status: 200, headers: { "access-control-allow-origin": "*", "access-control-expose-headers": "etag", etag: '"e"' }, body: "" });
  });
  await page.route("**/multipart/completions", (route) => route.fulfill({ json: {} }));
  await page.route("**/api/v1/admin/uploads/voice", (route) =>
    route.fulfill({ json: { status: "ready", error: null, retryable: false, duration_sec: 41, ...status } }),
  );
}

/** Brings the recorder of an empty answer into a state. */
async function record(page: Page, state: string, now: Date): Promise<void> {
  const recorder = page.getByTestId("recorder");
  if (state === "refused") {
    await recorder.getByRole("button", { name: "سجّل صوت" }).click();
    return expect(recorder).toContainText("المتصفح مانع المايك.");
  }
  if (state === "recording") return speakFor(page, 41, now);
  if (state === "ready") {
    await takeRecordings(page, {});
    await speakFor(page, 41, now);
    // As a phone does when somebody calls: no piece comes any more.
    await page.clock.setFixedTime(new Date(now.getTime() + 50_000));
    await expect(recorder).toContainText("التسجيل وقف عند 0:41.");
    await expect(recorder.getByText("جاهز", { exact: true })).toBeVisible();
    return expect(page.getByTestId("draft-state")).toHaveText("اتحفظ");
  }
  await takeRecordings(page, {
    sending: { arriving: 2 },
    stopped: { lost: true },
    silent: { status: { status: "failed", error: "VOICE_SILENT", duration_sec: null } },
  }[state] ?? {});
  await recorder.locator('input[type="file"]').setInputFiles({ name: "سؤال تجريبي.m4a", mimeType: "audio/mp4", buffer: Buffer.alloc(3 * PART) });
  await expect(recorder).toContainText({ sending: "بيترفع · 66%", stopped: "الرفع وقف.", silent: "التسجيل مفيهوش صوت." }[state] ?? "");
}

export async function openDesk(page: Page, path: string, state: (typeof DESK_STATES)[number], now: Date): Promise<void> {
  let question = BEFORE[state] ?? ASKED;
  await showWaiting(page);
  await page.addInitScript(inventMicrophone, state !== "refused");
  await page.route(/\/api\/v1\/admin\/questions\/[0-9a-f-]{36}$/, (route) => route.fulfill({ json: question }));
  await page.route("**/api/v1/admin/questions?tab=new", (route) => route.fulfill({ json: inboxOf(ROWS.new) }));
  await page.route("**/api/v1/admin/questions/*/draft", (route) => {
    if (state === "conflict") return refuse(route, 409, { code: "EDIT_CONFLICT" });
    const { text } = route.request().postDataJSON() as { text: string };
    question = { ...question, version: question.version + 1, status: "in_progress", answer: { ...ANSWER, text, voice: { ...VOICE, duration_sec: 41 }, visibility: "private" } };
    return route.fulfill({ json: question });
  });
  await page.route("**/api/v1/admin/questions/*/answer", (route) => {
    const sent_at = now.toISOString();
    question = { ...ANSWERED, version: question.version + 1, answer: { ...ANSWER, sent_at, sent_by: ME }, deliveries: [sending({ sent_at })] };
    return route.fulfill({ json: question });
  });
  await page.route("**/api/v1/admin/questions/*/publication", (route) => refuse(route, 422, { code: "PERSONAL_DETAILS_FOUND", findings: FOUND }));

  await page.goto(path, { waitUntil: "networkidle" });
  const desk = page.getByTestId("question");
  await expect(page.getByTestId("question-text")).toHaveText(ASKED.question);
  await expect(desk).toHaveAttribute("data-status", question.status);
  let shown = desk;

  if (state === "lesson") {
    await desk.getByRole("button", { name: "اربط بدرس" }).click();
    const picker = page.getByTestId("lesson-picker");
    await picker.getByRole("searchbox").fill("الحديث");
    await picker.getByRole("searchbox").press("Enter");
    await expect(picker.getByRole("listitem").first()).toBeVisible();
  }
  if (state === "conflict") {
    await desk.getByRole("textbox", { name: "الرد المكتوب" }).fill("[نص تاني لرد الشيخ]");
    question = { ...DRAFTED, version: 902 };
    await desk.getByRole("button", { name: "شوف اللي عنده" }).click();
    await expect(desk.getByRole("button", { name: "كمّل باللي كتبته" })).toBeVisible();
  }
  if (state === "delete") {
    await desk.getByRole("button", { name: "خيارات السؤال" }).click();
    await page.getByRole("menuitem", { name: "امسح السؤال نهائيًا" }).click();
    await expect(page.getByTestId("delete-question")).toBeVisible();
  }
  if (["recording", "refused", "sending", "stopped", "silent", "ready"].includes(state)) {
    await record(page, state, now);
    shown = page.getByTestId("recorder");
  }
  if (state === "sent") {
    await desk.getByRole("textbox", { name: "الرد المكتوب" }).fill(ANSWER.text);
    await desk.getByRole("button", { name: "إرسال الرد" }).click();
    await expect(desk.getByTestId("sent")).toBeVisible();
    await expect(desk.getByRole("link", { name: "السؤال اللي بعده" })).toBeVisible();
  }
  if (state === "correction") {
    await desk.getByRole("button", { name: "تعديل الرد" }).click();
    shown = page.getByTestId("correction");
  }
  if (state === "publish" || state === "findings" || state === "forgotten") {
    shown = page.getByTestId("publish-form");
    if (state === "forgotten") await expect(shown.getByTestId("name-gone")).toBeVisible();
    else if (state === "publish") await shown.getByRole("button", { name: "نشر", exact: true }).click();
    else {
      await shown.getByRole("textbox", { name: "عنوان السؤال" }).fill("سؤال سائل تجريبي عن الجمع في السفر");
      await shown.getByRole("textbox", { name: "نص السؤال" }).fill("سؤال تجريبي، ورقمي 01000000000");
      await shown.getByRole("checkbox").check();
      await shown.getByRole("button", { name: "نشر", exact: true }).click();
      await expect(page.getByTestId("findings")).toBeVisible();
    }
  }
  if (state === "failed" || state === "published") shown = page.getByTestId(state === "failed" ? "deliveries" : "publishing");
  await animationsOver(page);
  if (shown === desk) await page.evaluate(() => window.scrollTo(0, 0));
  else await shown.evaluate((element) => element.scrollIntoView({ block: "center" }));
  await page.mouse.move(0, 0);
}
