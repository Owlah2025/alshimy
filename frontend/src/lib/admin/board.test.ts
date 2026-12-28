import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import type { Board, Services, Waiting } from "../api/dashboard";
import { strings } from "../strings";
import { accountsNote, activityLine, playsNote, serviceLines, todoCards } from "./board";

const words = strings.board;
const now = new Date("2026-12-28T10:00:00Z");
const before = (hours: number) => new Date(now.getTime() - hours * 3_600_000).toISOString();

const quiet: Waiting = {
  questions: 0,
  to_publish: 0,
  failed_deliveries: 0,
  lessons: 0,
  grading: 0,
  oldest_question_at: null,
  oldest_grading_at: null,
  guessed: [],
  lessons_why: { marked: 0, lectures: 0, missing: 0, films: 0 },
};

test("what waits has its reason and leads to its place, and a zero stays quiet", () => {
  assert.deepEqual(todoCards(quiet, null, now), []);
  const cards = todoCards({ ...quiet, questions: 5, to_publish: 3, failed_deliveries: 1, oldest_question_at: before(49) }, null, now);
  assert.deepEqual(cards, [
    { id: "questions", count: 5, hint: "أقدم سؤال من يومين", href: "/admin/questions" },
    { id: "publish", count: 3, hint: words.hints.publish, href: "/admin/questions?tab=to_publish" },
    { id: "failed", count: 1, hint: words.hints.failed, href: "/admin/questions?tab=answered" },
    { id: "grading", count: 0, hint: null, href: "/admin/grading" },
    { id: "lessons", count: 0, hint: null, href: "/admin/series" },
  ]);
  // An essay alone is enough to be waited for.
  const essays = todoCards({ ...quiet, grading: 4, oldest_grading_at: before(73) }, null, now)[3];
  assert.deepEqual(essays, { id: "grading", count: 4, hint: "أقدم محاولة من 3 أيام", href: "/admin/grading" });
  // Nothing new, but somebody began an answer and left it.
  const begun = todoCards({ ...quiet, oldest_question_at: before(72) }, null, now)[0];
  assert.deepEqual(begun, { id: "questions", count: 0, hint: "أقدم سؤال لسه من غير رد من 3 أيام", href: "/admin/questions?tab=drafts" });
});

test("the card of the lessons says why, and leads to the list that has them", () => {
  const lessons = (why: Partial<Waiting["lessons_why"]>, film: string | null = null) => {
    const lessons_why = { ...quiet.lessons_why, ...why };
    const { hint, href } = todoCards({ ...quiet, lessons: 1, lessons_why }, film, now)[4];
    return [hint, href];
  };
  assert.deepEqual(lessons({ films: 1 }, "/admin/items/7"), ["فيديو فشل تجهيزه", "/admin/items/7"]);
  assert.deepEqual(lessons({ lectures: 2 }), ["2 فيديو اتغيّروا على يوتيوب", "/admin/series?tab=items"]);
  assert.deepEqual(lessons({ missing: 1 }), [words.hints.missing, "/admin/series"]);
  assert.deepEqual(lessons({ films: 3, marked: 1, lectures: 1, missing: 1 }, "/admin/items/7"), [
    `3 فيديو فشل تجهيزهم · 2 فيديو اتغيّروا على يوتيوب · ${words.hints.missing}`,
    "/admin/series",
  ]);
});

test("a week is compared with the one before it only when there was one", () => {
  const note = (plays: number, plays_before: number | null) => playsNote({ plays, plays_before });
  assert.equal(note(12, null), null);
  assert.deepEqual(note(112, 100), { change: "+12%", text: words.than, better: true });
  assert.deepEqual(note(90, 100), { change: "-10%", text: words.than, better: false });
  assert.deepEqual(note(1000, 999), { change: null, text: words.same, better: false });
  assert.deepEqual(note(5, 0), { change: null, text: words.noneBefore, better: false });
  assert.deepEqual(note(0, 0), { change: null, text: words.same, better: false });
});

test("new accounts are compared by their number", () => {
  const note = (accounts: number, accounts_before: number) => accountsNote({ accounts, accounts_before });
  assert.deepEqual(note(38, 33), { change: "+5", text: words.than, better: true });
  assert.deepEqual(note(1, 4), { change: "-3", text: words.than, better: false });
  assert.deepEqual(note(0, 0), { change: null, text: words.same, better: false });
  assert.deepEqual([0, 1, 2, 9, 12].map(words.passed), ["لسه مفيش ناجحين", "ناجح واحد", "ناجحين اتنين", "9 ناجحين", "12 ناجح"]);
});

test("every kind of the server's list has its sentence, and no sentence is of another", () => {
  const source = readFileSync(join(process.cwd(), "../backend/internal/dashboard/activity.go"), "utf8");
  const list = source.slice(source.indexOf("var sentences"), source.indexOf("// lastActivities"));
  const kinds = new Set([...list.matchAll(/admins\("(\w+)"\)|(?:admin|site): "(\w+)"|(?:questionReceived|filmFailed) += "(\w+)"/g)].flatMap((found) => found.slice(1).filter(Boolean)));
  assert.ok(kinds.size > 25, "the list was not found");
  assert.deepEqual([...kinds].sort(), Object.keys(words.sentences).sort());
});

test("a sentence names the admin and the title, and never what is not there", () => {
  const line = (activity: Partial<Board["activity"][number]>) =>
    activityLine({ at: now.toISOString(), kind: "published", by: null, text: null, link: null, ...activity });
  assert.deepEqual(line({ by: "أدمن أول", text: "درس تجريبي" }), { text: "أدمن أول نشر «درس تجريبي»", tone: "good" });
  assert.equal(line({})?.text, "أدمن نشر درس أو سلسلة");
  assert.deepEqual(line({ kind: "film_failed", text: "درس تجريبي" }), { text: "فيديو «درس تجريبي» فشل تجهيزه", tone: "bad" });
  assert.deepEqual(line({ kind: "question_received" }), { text: "سؤال جديد", tone: "question" });
  assert.equal(line({ kind: "settings", by: "أدمن أول" })?.tone, "other");
  // A server that is newer than the page.
  assert.equal(line({ kind: "something_new" as "settings" }), null);
  for (const says of Object.values(words.sentences)) assert.doesNotMatch(says("أدمن أول", null), /null|undefined/);
});

const good: Services = {
  youtube: { state: "ok", used: 1820, limit: 10000, checked_at: before(0), problem: null },
  email: { state: "ok", sent: 12, limit: 100, waiting: 0, full: false },
  telegram: { state: "ok", waiting: 0, since: null, checked_at: before(0) },
  storage: { state: "ok", bytes: 86e9, dollars: 1.14, checked_at: before(3) },
  video: { state: "ok", failed: 0, link: null, preparing: 1, waiting: 0 },
  backup: { state: "ok", at: "2026-12-28T01:00:00Z" },
};

/** The badge and the text of one service, with `change` in place of what it says when all is well. */
function said<K extends keyof Services>(id: K, change: Partial<Services[K]> = {}): [badge: string, detail: string] {
  const line = serviceLines({ ...good, [id]: { ...good[id], ...change } }, now).find((one) => one.id === id)!;
  return [line.badge, line.detail];
}

test("each service says how it does", () => {
  assert.deepEqual(serviceLines(good, now).map(({ id, state }) => `${id} ${state}`), ["youtube ok", "email ok", "telegram ok", "storage ok", "video ok", "backup ok"]);
  assert.deepEqual(said("youtube"), ["شغالة", "المستهلك النهارده 1,820 من 10,000"]);
  assert.deepEqual(said("email"), ["تمام", "12 من 100 النهارده"]);
  assert.deepEqual(said("telegram"), ["شغال", strings.settings.questions.bot.works]);
  assert.deepEqual(said("storage"), ["شغال", "86 جيجا · حوالي 1.14 دولار الشهر ده · من غير النسخ الاحتياطية"]);
  assert.deepEqual(said("video"), ["شغال", "1 بيتجهز"]);
  assert.deepEqual(said("backup"), ["تمام", "آخر نسخة النهارده 3:00 ص"]);
});

test("each fault has its own words", () => {
  assert.deepEqual(said("youtube", { state: "bad", problem: "quota" }), ["فيها مشكلة", strings.liveScreen.problems.quota]);
  assert.deepEqual(said("youtube", { state: "bad", problem: "channel_not_found" }), ["فيها مشكلة", strings.settings.youTubeLine.channel_not_found]);
  assert.deepEqual(said("youtube", { state: "bad", problem: "http_500" }), ["فيها مشكلة", strings.liveScreen.problems.unavailable]);
  assert.deepEqual(said("youtube", { state: "warn", used: 8000 }), ["قربت على الحد", "المستهلك النهارده 8,000 من 10,000"]);
  assert.deepEqual(said("youtube", { state: "warn", checked_at: before(2) }), ["متأخرة", "آخر فحص من ساعتين"]);
  assert.deepEqual(said("youtube", { state: "warn", checked_at: null }), ["متأخرة", words.youTube.neverChecked]);
  assert.deepEqual(said("youtube", { state: "off", used: 0 }), ["مش متوصلة", strings.settings.youTubeLine.not_connected]);

  assert.deepEqual(said("email", { state: "warn", sent: 84 }), ["قربت على الحد", "84 من 100 النهارده"]);
  assert.deepEqual(said("email", { state: "warn", sent: 100, full: true, waiting: 3 }), ["وصلنا للحد", "100 من 100 النهارده · 3 ردود هتتبعت بكرة"]);
  assert.deepEqual(said("email", { state: "warn", sent: 100, full: true, waiting: 1 }), ["وصلنا للحد", "100 من 100 النهارده · رد واحد هيتبعت بكرة"]);
  assert.deepEqual(said("email", { state: "warn", sent: 100, full: true }), ["وصلنا للحد", "100 من 100 النهارده · الباقي هيتبعت بكرة"]);
  assert.deepEqual(said("email", { sent: 7, limit: 0 }), ["تمام", "7 النهارده"]);
  assert.deepEqual(said("email", { state: "off", sent: 0 }), ["مش متوصلة", words.email.offDetail]);

  assert.deepEqual(said("telegram", { state: "bad", since: before(3) }), ["مش بيرد", "مش بيرد من 3 ساعات. الردود بتروح بالإيميل."]);
  assert.deepEqual(said("telegram", { state: "bad" }), ["مش بيرد", strings.settings.questions.bot.silent]);
  assert.deepEqual(said("telegram", { state: "warn", checked_at: before(5) }), ["متأخر", "آخر فحص من 5 ساعات"]);
  assert.deepEqual(said("telegram", { state: "off", checked_at: null }), ["مش متوصل", strings.settings.questions.bot.none]);

  assert.deepEqual(said("storage", { state: "warn", checked_at: before(73), bytes: 1.25e9, dollars: 0 }), ["متأخر", "آخر حساب من 3 أيام · 1.3 جيجا · ببلاش لحد 10 جيجا"]);
  assert.deepEqual(said("storage", { bytes: 3e8, dollars: 0 }), ["شغال", "300 ميجا · ببلاش لحد 10 جيجا"]);
  assert.deepEqual(said("storage", { state: "off", checked_at: null }), ["لسه ما اتحسبش", words.storage.offDetail]);

  assert.deepEqual(said("video", { state: "bad", failed: 1, link: "/admin/items/7", waiting: 2 }), ["فيه مشكلة", "1 بيتجهز · 2 مستني دوره"]);
  assert.deepEqual(serviceLines({ ...good, video: { ...good.video, state: "bad", failed: 1, link: "/admin/items/7" } }, now)[4].link, { href: "/admin/items/7", label: "1 فيديو فشل" });
  assert.deepEqual(said("video", { state: "bad", failed: 1 }), ["فيه مشكلة", "1 فيديو فشل · 1 بيتجهز"]);
  assert.deepEqual(said("video", { preparing: 0 }), ["شغال", words.video.none]);
  assert.deepEqual(said("video", { state: "bad", failed: 2, link: "/admin/items/7", preparing: 0 }), ["فيه مشكلة", ""]);

  assert.deepEqual(said("backup", { at: "2026-12-27T01:00:00Z" }), ["تمام", "آخر نسخة إمبارح 3:00 ص"]);
  assert.deepEqual(said("backup", { state: "bad", at: before(75) }), ["متأخرة", "آخر نسخة من 3 أيام"]);
  assert.deepEqual(said("backup", { state: "off", at: null }), ["لسه مفيش", words.backup.offDetail]);
});

test("the bar shows a share of a limit, and none without one", () => {
  const share = (change: Partial<Services>) => serviceLines({ ...good, ...change }, now).map((line) => line.share);
  assert.deepEqual(share({}), [0.182, 0.12, undefined, undefined, undefined, undefined]);
  assert.equal(share({ email: { ...good.email, sent: 130 } })[1], 1);
  assert.equal(share({ email: { ...good.email, limit: 0 } })[1], undefined);
  assert.equal(share({ youtube: { ...good.youtube, state: "off" } })[0], undefined);
});
