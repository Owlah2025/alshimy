import type { Activity, ActivityKind, Services, ServiceState, Waiting, Week } from "../api/dashboard";
import { countOf } from "../formatters/count";
import { dayNumber } from "../formatters/lesson-date";
import { clockInCairo, todayInCairo } from "../formatters/relative-day";
import { since } from "../formatters/since";
import { inboxHref } from "../questions/inbox";
import { strings } from "../strings";

/** What «الرئيسية» of the panel says of the numbers it gets, without the page (spec 006, US9). */

const words = strings.board;

export type TodoCard = {
  id: keyof typeof words.cards;
  count: number;
  /** Null for a card that has nothing to do. */
  hint: string | null;
  href: string;
};

/** The five cards of «محتاج منك», or none when nothing waits. `film`: the lesson whose film failed first. */
export function todoCards(waiting: Waiting, film: string | null, now: Date): TodoCard[] {
  const { questions, to_publish, failed_deliveries, lessons, grading, oldest_question_at, oldest_grading_at } = waiting;
  if (questions + to_publish + failed_deliveries + lessons + grading === 0 && oldest_question_at === null) return [];
  const oldest = oldest_question_at === null ? null : since(new Date(oldest_question_at), now);
  const says = questions > 0 ? words.hints.oldest : words.hints.oldestBegun;
  return [
    { id: "questions", count: questions, hint: oldest && says(oldest), href: inboxHref({ tab: questions === 0 && oldest ? "drafts" : "new" }) },
    { id: "publish", count: to_publish, hint: to_publish > 0 ? words.hints.publish : null, href: inboxHref({ tab: "to_publish" }) },
    { id: "failed", count: failed_deliveries, hint: failed_deliveries > 0 ? words.hints.failed : null, href: inboxHref({ tab: "answered" }) },
    { id: "grading", count: grading, hint: oldest_grading_at && words.hints.oldestAttempt(since(new Date(oldest_grading_at), now)), href: "/admin/grading" },
    { id: "lessons", count: lessons, ...lessonsWhy(waiting.lessons_why, film) },
  ];
}

function lessonsWhy({ marked, lectures, missing, films }: Waiting["lessons_why"], film: string | null): Pick<TodoCard, "hint" | "href"> {
  const why = [
    films > 0 ? words.hints.films(films) : null,
    marked + lectures > 0 ? words.hints.changed(marked + lectures) : null,
    missing > 0 ? words.hints.missing : null,
  ].filter((reason) => reason !== null);
  const list = lectures > 0 ? "/admin/series?tab=items" : "/admin/series";
  return {
    hint: why.length > 0 ? why.join(" · ") : null,
    href: marked + missing > 0 ? "/admin/series" : films > 0 && film !== null ? film : list,
  };
}

export type PlaysNote = { change: string | null; text: string; better: boolean };

/** How many plays there were against the seven days before; null until that can be said. */
export function playsNote({ plays, plays_before: before }: Pick<Week, "plays" | "plays_before">): PlaysNote | null {
  if (before === null) return null;
  if (before === 0 && plays > 0) return { change: null, text: words.noneBefore, better: false };
  const percent = before === 0 ? 0 : Math.round(((plays - before) / before) * 100);
  if (percent === 0) return { change: null, text: words.same, better: false };
  return { change: `${percent > 0 ? "+" : ""}${percent}%`, text: words.than, better: percent > 0 };
}

/** New accounts against the seven days before: by their number, because one of two is no «50%». */
export function accountsNote({ accounts, accounts_before }: Pick<Week, "accounts" | "accounts_before">): PlaysNote {
  const more = accounts - accounts_before;
  if (more === 0) return { change: null, text: words.same, better: false };
  return { change: `${more > 0 ? "+" : ""}${more.toLocaleString("en")}`, text: words.than, better: more > 0 };
}

/** The colour of the dot. The sentence says the same in words. */
export type Tone = "question" | "good" | "bad" | "other";

const tones: Partial<Record<ActivityKind, Tone>> = {
  question_received: "question",
  question_answered: "question",
  answer_changed: "question",
  question_published: "question",
  question_unpublished: "question",
  question_closed: "question",
  question_deleted: "question",
  created: "good",
  lesson_from_youtube: "good",
  imported: "good",
  published: "good",
  restored: "good",
  video_ready: "good",
  exam_published: "good",
  result_released: "good",
  gone_from_youtube: "bad",
  film_failed: "bad",
};

/** Null for a kind that this page does not know yet. */
export function activityLine({ kind, by, text }: Activity): { text: string; tone: Tone } | null {
  const says: ((admin: string, title: string | null) => string) | undefined = words.sentences[kind];
  return says ? { text: says(by ?? words.someAdmin, text), tone: tones[kind] ?? "other" } : null;
}

export type ServiceLine = {
  id: keyof Services;
  state: ServiceState;
  badge: string;
  detail: string;
  /** Before the detail: the way to what is wrong. */
  link?: { href: string; label: string };
  /** How much of a limit is used, from 0 to 1. */
  share?: number;
};

const parts = (...all: (string | null)[]) => all.filter((part) => part !== null).join(" · ");
const number = (count: number) => count.toLocaleString("en");
const nearly = (used: number, limit: number) => limit > 0 && used >= limit * 0.8;
const shareOf = (used: number, limit: number) => (limit > 0 ? Math.min(1, used / limit) : undefined);

/** «حالة الخدمات», in the order of the artboard. */
export function serviceLines({ youtube, email, telegram, storage, video, backup }: Services, now: Date): ServiceLine[] {
  const ago = (moment: string) => since(new Date(moment), now);
  return [
    { id: "youtube", state: youtube.state, ...youTubeLine(youtube, ago) },
    { id: "email", state: email.state, ...emailLine(email) },
    { id: "telegram", state: telegram.state, ...telegramLine(telegram, ago) },
    { id: "storage", state: storage.state, ...storageLine(storage, ago) },
    { id: "video", state: video.state, ...videoLine(video) },
    { id: "backup", state: backup.state, ...backupLine(backup, ago, now) },
  ];
}

type Says = Omit<ServiceLine, "id" | "state">;
type Ago = (moment: string) => string;

function youTubeLine({ state, used, limit, checked_at, problem }: Services["youtube"], ago: Ago): Says {
  const says = words.youTube;
  if (state === "off") return { badge: says.off, detail: strings.settings.youTubeLine.not_connected };
  const share = shareOf(used, limit);
  if (state === "bad") return { badge: says.broken, detail: youTubeProblem(problem), share };
  const usage = says.used(number(used), number(limit));
  if (state === "ok") return { badge: says.on, detail: usage, share };
  if (nearly(used, limit)) return { badge: words.nearLimit, detail: usage, share };
  return { badge: says.late, detail: checked_at === null ? says.neverChecked : words.checked(ago(checked_at)), share };
}

/** The sentences of 004: of the channel's link, or of the last check. */
function youTubeProblem(problem: string | null): string {
  const known: Record<string, string | undefined> = { ...strings.settings.youTubeLine, ...strings.liveScreen.problems };
  return known[problem ?? ""] ?? strings.liveScreen.problems.unavailable;
}

function emailLine({ state, sent, limit, waiting, full }: Services["email"]): Says {
  const says = words.email;
  if (state === "off") return { badge: says.off, detail: says.offDetail };
  const count = limit > 0 ? says.sentOf(number(sent), number(limit)) : says.sent(number(sent));
  const share = shareOf(sent, limit);
  if (!full) return { badge: state === "ok" ? says.on : words.nearLimit, detail: count, share };
  const rest = waiting > 0 ? says.tomorrow(countOf(waiting, "adminAnswer"), waiting === 1) : says.restTomorrow;
  return { badge: words.overLimit, detail: parts(count, rest), share };
}

function telegramLine({ state, since: silent, checked_at }: Services["telegram"], ago: Ago): Says {
  const says = words.telegram;
  if (state === "bad") {
    return { badge: says.silent, detail: silent === null ? strings.settings.questions.bot.silent : says.silentDetail(ago(silent)) };
  }
  if (state === "warn" && checked_at !== null) return { badge: says.late, detail: words.checked(ago(checked_at)) };
  return state === "off"
    ? { badge: says.off, detail: strings.settings.questions.bot.none }
    : { badge: says.on, detail: strings.settings.questions.bot.works };
}

/** The storage is paid by the thousand million bytes, so that is its gigabyte here. */
function sizeOf(bytes: number): string {
  if (bytes < 1e9) return words.storage.megabytes(Math.round(bytes / 1e6));
  const gigabytes = bytes / 1e9;
  return words.storage.gigabytes(gigabytes < 10 ? String(Number(gigabytes.toFixed(1))) : number(Math.round(gigabytes)));
}

function storageLine({ state, bytes, dollars, checked_at }: Services["storage"], ago: Ago): Says {
  const says = words.storage;
  if (state === "off" || checked_at === null) return { badge: says.off, detail: says.offDetail };
  const late = state === "warn";
  const price = dollars > 0 ? parts(says.price(dollars.toFixed(2)), says.withoutBackups) : says.free;
  return { badge: late ? says.late : says.on, detail: parts(late ? says.counted(ago(checked_at)) : null, sizeOf(bytes), price) };
}

function videoLine({ state, failed, link, preparing, waiting }: Services["video"]): Says {
  const says = words.video;
  const onTheWay = parts(preparing > 0 ? says.preparing(preparing) : null, waiting > 0 ? says.queued(waiting) : null);
  if (state !== "bad") return { badge: says.on, detail: onTheWay || says.none };
  if (link === null) return { badge: says.broken, detail: parts(says.failed(failed), onTheWay || null) };
  return { badge: says.broken, detail: onTheWay, link: { href: link, label: says.failed(failed) } };
}

function backupLine({ state, at }: Services["backup"], ago: Ago, now: Date): Says {
  const says = words.backup;
  if (state === "off" || at === null) return { badge: says.off, detail: says.offDetail };
  if (state !== "ok") return { badge: says.late, detail: says.last(ago(at)) };
  const made = new Date(at);
  const days = dayNumber(todayInCairo(now)) - dayNumber(todayInCairo(made));
  const clock = clockInCairo(made);
  return { badge: says.on, detail: says.last(days === 0 ? says.today(clock) : says.yesterday(clock)) };
}
