import { KAHF, NAWAWI, QASWA, SEEDED_QUESTION_ID } from "../public/pages";
import { EXAMINED, HELD_SERIES_ID, IMPORTED_SERIES_ID, LOCKED_STUDENT, SEEDED_ITEM_ID, SEEDED_SERIES_ID } from "../session/principals";
import type { SeedSet } from "../seed-set";

/**
 * Every page that CI photographs, by data set, and which of them Ahmed has accepted. The pictures
 * (screenshots.spec.ts), the comparison with the baselines (baselines.spec.ts) and the number of
 * pictures CI expects all come from this list, so a new screen is added here and nowhere else.
 *
 * `accepted: true` means that the page has its pictures in `baselines/` and that any changed pixel
 * fails the check. To accept a page, copy the pictures of CI's Screenshots job into `baselines/` and
 * set it to true, in a commit of its own, once Ahmed has accepted them (constitution II).
 *
 * A route ending in `#menu` is that page with the menu open, which exists below 1024 px only; `#audio` and
 * `#share` are a lesson with «صوت فقط» chosen and with the share menu open, `#listened` is a page on a device that heard two
 * lessons and stopped in the third, `#ended` is a lesson that was played to its end, and `#cancelled` is the schedule's form
 * of the cancelled lesson. `#own-sessions` is المديرين scrolled to the list of the admin's own sessions (009, D9),
 * and `#asked` is the sign-in form while the human check asks the visitor to press its box (009, D6).
 * `/admin/import#preview` is the import with a playlist read, and `#done` after it. `#youtube` is
 * a series with its block «يوتيوب» in view, `#missing` one with the list of its missing videos open, and `#link`
 * a lesson with a link in it that the site cannot play. `/#live` is the front page with a stream from YouTube, `/#live-card` with one from
 * Telegram and `/#promo` with an announcement. `/admin/live#idle` and `#on` are the live screen without and with a stream by hand, and
 * `/admin/live#promo` with the form of an announcement. `/admin/series#unfound` has the question of the daily check, with its list
 * open. `#films` is the table of a series whose lessons have films of ours in every state, and `#film-…` the box «فيديو مرفوع» of one
 * lesson in the state that follows (005, D7 to D20). `#own-…` is a lesson with a film of ours at a visitor's (005, D1 to D6).
 * `/ask#ask-…` is the form of «اسأل الشيخ» with a question in it, in the state that follows (006, D1 to D5), and
 * `/ask/track/picture#track-…` the private page of a question (D2, D6 to D8). `/admin#full`, `#quiet` and `#faults` are
 * «الرئيسية» of the panel on such a day (006, D17 to D19). `/admin/questions#inbox-…` is a part of the inbox with questions in it
 * (D12), and `/admin/questions/<id>#desk-…` the page of one question in the state that follows (D13 to D16).
 * `#sign-…`, `#account-…`, `#start-…`, `#card-…` and `#attempt-…` are the pages of a student's account and exams (007, D1 to D17),
 * and `#build-…`, `#grade-…` and `#student-…` those of the panel about them (D18 to D25).
 */
export type Picture = {
  route: string;
  /** The file name before `-390-light.png`. */
  name: string;
  accepted: boolean;
  /** The answer the page must have, when it is not 200. */
  status?: number;
};

const accepted = (name: string, route: string): Picture => ({ route, name, accepted: true });

/** A page that Ahmed has not accepted yet. */
const waits = (name: string, route: string): Picture => ({ route, name, accepted: false });

/** Caddy shows this file while the site is closed for a release (009, D8). No address of the site leads to it. */
export const MAINTENANCE = "maintenance.html";

/**
 * The states of the box «فيديو مرفوع» that have a picture (005), then the windows before something is lost, then the sound.
 * `sending`, `stopped` and `queued` also show the line at the bottom of the page.
 */
export const FILM_STATES = [
  ...["new", "empty", "sending", "stopped", "queued", "away", "theirs", "checking", "waiting", "preparing"],
  ...["ready", "soundless", "silent", "failed", "cancel", "replace", "back", "remove", "sound"],
] as const;

/** The states of our film on the page of its lesson. The film is a still picture, stopped at 1:15 of five minutes. */
export const OWN_STATES = ["closed", "playing", "audio", "quality", "resume", "ended", "broken", "unplayable", "silent"] as const;

/** The states of the form of «اسأل الشيخ», beside the empty one. */
export const ASK_STATES = ["similar", "slip", "wrong", "limit", "network", "leave"] as const;

/** The states of a private page: right after sending, connected to the bot, answered with all three, and the rest of D7 and D8. */
export const TRACK_STATES = ["sent", "linked", "answered", "closed", "failed", "unknown"] as const;

/** The inbox: its six parts, then choosing many, closing them, and a search over all parts. */
export const INBOX_STATES = ["new", "drafts", "answered", "closed", "to_publish", "published", "choose", "close", "found"] as const;

/** One question in the panel: before its answer is sent, its recording, after it was sent, and on its way to everybody. */
export const DESK_STATES = [
  ...["empty", "draft", "lesson", "conflict", "delete"],
  ...["recording", "refused", "sending", "stopped", "silent", "ready"],
  ...["sent", "failed", "correction", "closed", "publish", "findings", "published"],
] as const;

/** The forms of an account (007, D1 to D6), beside the empty ones. */
export const SIGN_STATES = ["hint", "wrong", "full", "code", "code-wrong", "stopped", "done", "mistake", "password"] as const;

/** The page before an exam as a student finds it (D12). A visitor's has no state. */
export const START_STATES = ["open", "window", "running", "waiting", "passed", "spent", "closed", "name", "again"] as const;

/** The card of an exam on the page of its series, for a student. */
export const CARD_STATES = ["left", "running", "waiting", "passed", "spent"] as const;

/** «حسابي» (D7 to D10). */
export const ACCOUNT_STATES = ["exams", "listening", "empty", "locked", "name", "telegram", "delete"] as const;

/** An attempt while it runs, and its result (D13 to D17). */
export const ATTEMPT_STATES = [
  ...["choice", "true-false", "essay", "unsaved", "last", "elsewhere", "submit", "over"],
  ...["waiting", "late", "reopened", "passed", "failed", "spent", "between"],
] as const;

/** The builder of an exam (D18 to D21), its windows, and the preview. */
export const BUILD_STATES = ["choice", "true-false", "essay", "missing", "changed", "structure", "wording", "close", "preview"] as const;

/** Grading (D24): the list, and one attempt before and after its result goes out. */
export const GRADE_STATES = ["queue", "none", "waiting", "ready", "released", "overtaken", "graded", "reopen", "delete"] as const;

/** One student in the panel (D25). */
export const STUDENT_STATES = ["account", "locked", "stop", "password", "delete"] as const;

/** An attempt of the pictures. Nothing with this id is stored. */
export const ATTEMPT_PATH = "/me/attempts/a77e3000-0000-0000-0000-000000000099";
/** Of the seeder (`attempts_test.go`): one that was passed, and one that waits. */
const GRADED_ATTEMPT = "a77e3000-0000-0000-0000-000000000002";
const WAITING_ATTEMPT = "a77e3000-0000-0000-0000-000000000004";

const series = `/admin/series/${SEEDED_SERIES_ID}`;
const nawawi = `/series/${NAWAWI.slug}`;
const exam = `/exams/${NAWAWI.slug}`;

export const PICTURES: Record<SeedSet, Picture[]> = {
  // Ahmed accepted the layouts of 001 on 2026-12-19, the content admin of 002 on 2026-12-21, and the public site and the tabs
  // of the settings on 2026-12-22. On 2026-12-23 he accepted the lessons, the lectures, the small player and the changed عام and
  // not-found.
  // On the same day he accepted the check's box, the maintenance page, the list of the admin's sessions, and the menus without
  // the sections that are not built (009), which are on almost every picture; and the question of the daily check (004).
  // 005 opens «فيديو مرفوع» in the form of a lesson. On 2026-12-25 he accepted that form on every picture that has it, the table
  // with films of ours, the changed privacy page, every state of a film in that form and on the page of its lesson, and the
  // styleguide.
  base: [
    accepted("auth-login", "/auth/login"),
    accepted("human-check-box", "/auth/login#asked"),
    accepted("maintenance", MAINTENANCE),
    accepted("admin-menu", "/admin#menu"),
    ...["full", "quiet", "faults"].map((day) => ({ ...accepted(`admin-dashboard-${day}`, `/admin#${day}`), accepted: false })),
    accepted("admin-series", "/admin/series"),
    accepted("admin-series-tab-items", "/admin/series?tab=items"),
    accepted("admin-series-tab-taxonomy", "/admin/series?tab=taxonomy"),
    accepted("admin-series-tab-trash", "/admin/series?tab=trash"),
    accepted("admin-series-new", "/admin/series/new"),
    accepted("admin-series-one-lesson-4", `${series}?lesson=4`),
    accepted("admin-series-one-bulk-audio", `${series}/bulk-audio#files`),
    accepted("admin-items-one", `/admin/items/${SEEDED_ITEM_ID}`),
    accepted("admin-settings", "/admin/settings"),
    accepted("admin-settings-tab-admins", "/admin/settings?tab=admins"),
    accepted("own-sessions", "/admin/settings?tab=admins#own-sessions"),
    accepted("admin-settings-tab-channels", "/admin/settings?tab=channels"),
    accepted("admin-import", "/admin/import"),
    accepted("admin-import-preview", "/admin/import#preview"),
    accepted("admin-import-done", "/admin/import#done"),
    accepted("admin-series-unfound", "/admin/series#unfound"),
    accepted("admin-live", "/admin/live#idle"),
    accepted("admin-live-on", "/admin/live#on"),
    accepted("admin-series-films", `${series}#films`),
    ...FILM_STATES.map((state) => accepted(`admin-film-${state}`, `${series}?lesson=4#film-${state}`)),
    // The base data has no schedule and no mosque details.
    accepted("schedule-empty", "/schedule"),
    accepted("about-empty", "/about"),
    accepted("admin-settings-tab-schedule-empty", "/admin/settings?tab=schedule"),
    { ...accepted("admin-settings-tab-questions", "/admin/settings?tab=questions"), accepted: false },
    { ...accepted("admin-questions", "/admin/questions"), accepted: false },
    ...INBOX_STATES.map((state) => {
      const tab = ["drafts", "answered", "closed", "to_publish", "published"].includes(state) ? `?tab=${state}` : "";
      return { ...accepted(`admin-questions-${state.replace("_", "-")}`, `/admin/questions${tab}#inbox-${state}`), accepted: false };
    }),
    { ...accepted("admin-not-found", "/admin/questions/00000000-0000-0000-0000-000000000000"), accepted: false, status: 404 },
    // The intake is closed until an admin opens it (006, D4).
    { ...accepted("ask-closed", "/ask"), accepted: false },
    // Nothing is published in this set (006).
    { ...accepted("qa-empty", "/qa"), accepted: false },
    // Exams, grading and students (007).
    waits("admin-exams", "/admin/exams"),
    ...BUILD_STATES.map((state) => waits(`admin-exam-${state}`, `/admin/exams/${SEEDED_SERIES_ID}#build-${state}`)),
    waits("admin-exam-attempts", `/admin/exams/${SEEDED_SERIES_ID}?tab=attempts`),
    ...GRADE_STATES.map((state) => {
      const attempt = state === "queue" || state === "none" ? "" : state === "graded" || state === "reopen" ? `/${GRADED_ATTEMPT}` : `/${WAITING_ATTEMPT}`;
      return waits(`admin-grading-${state}`, `/admin/grading${attempt}#grade-${state}`);
    }),
    waits("admin-settings-tab-students", "/admin/settings?tab=students"),
    ...STUDENT_STATES.map((state) =>
      waits(`admin-student-${state}`, `/admin/students/${(state === "locked" ? LOCKED_STUDENT : EXAMINED.graded).accountID}#student-${state}`),
    ),
    // A development page. It had no baseline before he accepted it with 005.
    accepted("styleguide", "/styleguide"),
  ],
  public: [
    accepted("home", "/"),
    accepted("home-menu", "/#menu"),
    accepted("home-live", "/#live"),
    accepted("home-live-card", "/#live-card"),
    accepted("series", "/series"),
    accepted("series-category", "/series?category=فقه"),
    accepted("series-detail", nawawi),
    accepted("lesson-video", `${nawawi}/3`),
    accepted("lesson-audio", `${nawawi}/3#audio`),
    accepted("lesson-share", `${nawawi}/3#share`),
    accepted("lesson-resume", `${nawawi}/3#listened`),
    accepted("lesson-ended", `${nawawi}/3#ended`),
    ...OWN_STATES.map((state) => accepted(`lesson-own-${state}`, `${nawawi}/3#own-${state}`)),
    accepted("series-detail-marks", `${nawawi}#listened`),
    accepted("mini-player", `/series#listened`),
    accepted("lectures", "/lectures"),
    accepted("lecture", `/lectures/${QASWA.slug}`),
    accepted("category", "/category/رقائق"),
    accepted("schedule", "/schedule"),
    accepted("about", "/about"),
    { ...accepted("ask", "/ask"), accepted: false },
    ...ASK_STATES.map((state) => ({ ...accepted(`ask-${state}`, `/ask#ask-${state}`), accepted: false })),
    ...TRACK_STATES.map((state) => ({ ...accepted(`track-${state}`, `/ask/track/picture#track-${state}`), accepted: false })),
    { ...accepted("qa", "/qa"), accepted: false },
    { ...accepted("qa-none", "/qa?q=زلزال"), accepted: false },
    { ...accepted("question", `/qa/${KAHF.address}`), accepted: false },
    ...DESK_STATES.map((state) => ({ ...accepted(`admin-question-${state}`, `/admin/questions/${SEEDED_QUESTION_ID}#desk-${state}`), accepted: false })),
    // Accounts and exams (007).
    waits("signup", "/auth/signup"),
    ...(["hint", "wrong", "full", "code", "code-wrong", "stopped", "done"] as const).map((state) => waits(`signup-${state}`, `/auth/signup#sign-${state}`)),
    waits("login-mistake", "/auth/login#sign-mistake"),
    waits("reset", "/auth/reset"),
    ...(["code", "password", "done"] as const).map((state) => waits(`reset-${state}`, `/auth/reset#sign-${state}`)),
    ...ACCOUNT_STATES.map((state) => waits(`account-${state}`, `/me#account-${state}`)),
    waits("exams", "/exams"),
    waits("exam", exam),
    ...START_STATES.map((state) => waits(`exam-${state}`, `${exam}#start-${state}`)),
    ...CARD_STATES.map((state) => waits(`exam-card-${state}`, `${nawawi}#card-${state}`)),
    ...ATTEMPT_STATES.map((state) => waits(`attempt-${state}`, `${ATTEMPT_PATH}#attempt-${state}`)),
    accepted("privacy", "/privacy"),
    accepted("admin-settings-tab-schedule", "/admin/settings?tab=schedule"),
    accepted("admin-settings-tab-schedule-form", "/admin/settings?tab=schedule#cancelled"),
    accepted("search", "/search?q=الصلاة"),
    accepted("search-none", "/search?q=زلزال"),
    { ...accepted("not-found", "/not-a-page"), status: 404 },
  ],
  youtube: [
    accepted("admin-series-youtube", `/admin/series/${IMPORTED_SERIES_ID}#youtube`),
    accepted("admin-series-needs-review", "/admin/series"),
    accepted("admin-series-video-gone", `/admin/series/${IMPORTED_SERIES_ID}?lesson=3`),
    accepted("admin-series-link-check", `/admin/series/${IMPORTED_SERIES_ID}?lesson=1#link`),
    accepted("admin-live-promos", "/admin/live#idle"),
    accepted("admin-live-promo-form", "/admin/live#promo"),
    accepted("home-promo", "/#promo"),
    accepted("admin-series-missing", `/admin/series/${HELD_SERIES_ID}#missing`),
  ],
};

export function opensMenu(route: string): boolean {
  return route.endsWith("#menu");
}

/** Whether a picture exists at this width. */
export function photographedAt(picture: Picture, width: number): boolean {
  return width < 1024 || !opensMenu(picture.route);
}
