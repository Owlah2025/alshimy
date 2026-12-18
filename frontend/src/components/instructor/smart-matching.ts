/**
 * Smart Matching (D-119 item 12): where each file of a bulk video upload should go.
 *
 * Everything here is a proposal. A row is resolved only when the Instructor has a destination for
 * it — an existing Lesson, a new Lesson they name in a Section they choose, or "do not upload" —
 * and the batch can be confirmed only when every row is resolved, no two files go to the same
 * Lesson, and every new Lesson has a title. Nothing is uploaded or created by this module: it
 * reads the curriculum and the file names and returns rows; the caller acts only on Confirm.
 */

export type MatchLesson = {
  id: string;
  title_ar: string;
  title_en: string;
  archived?: boolean;
  video_asset_version_id?: string | null;
  media_copy_state?: string | null;
};

export type MatchSection = {
  id: string;
  title_ar: string;
  title_en: string;
  lessons?: MatchLesson[] | null;
};

export type MatchFile = { name: string; size: number; type: string };

export type MatchReason =
  | { kind: "POSITION"; section: number; lesson: number }
  | { kind: "NUMBER"; lesson: number }
  | { kind: "TITLE" };

export type MatchDestination =
  | { kind: "LESSON"; lessonID: string }
  | { kind: "NEW"; sectionID: string; titleAr: string; titleEn: string }
  | { kind: "SKIP" }
  | { kind: "NONE" };

export type MatchRow = {
  file: MatchFile;
  destination: MatchDestination;
  /** The proposal as first made, so the UI can tell a suggestion from the Instructor's own choice. */
  proposedLessonID: string | null;
  score: number;
  reason: MatchReason | null;
};

/** Proposals below this are not made: the file is left for the Instructor to place. */
export const PROPOSAL_THRESHOLD = 0.5;
/** At or above this a proposal is shown as a strong match rather than "check this". */
export const STRONG_MATCH = 0.8;

const ARABIC_INDIC = "٠١٢٣٤٥٦٧٨٩";
const EXTENDED_ARABIC_INDIC = "۰۱۲۳۴۵۶۷۸۹";

/** Lowercase, Western digits, no extension, no diacritics, separators as single spaces. */
export function normalizeName(value: string): string {
  return value
    .replace(/\.[a-z0-9]{2,4}$/i, "")
    .replace(/[٠-٩]/g, (digit) => String(ARABIC_INDIC.indexOf(digit)))
    .replace(/[۰-۹]/g, (digit) => String(EXTENDED_ARABIC_INDIC.indexOf(digit)))
    .replace(/[ً-ْٰـ]/g, "")
    .replace(/[أإآ]/g, "ا")
    .replace(/ة/g, "ه")
    .replace(/ى/g, "ي")
    .toLowerCase()
    .replace(/[_.\-–—()[\]{},+]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

const STOP_WORDS = new Set([
  "the", "a", "an", "and", "of", "to", "in", "on", "for", "part", "final", "v1", "v2", "v3",
  "video", "lecture", "lesson", "recording", "new", "copy", "edit", "mp4", "mov",
  "في", "من", "الى", "على", "و", "درس", "الدرس", "محاضره", "فيديو",
]);

function words(value: string): string[] {
  return normalizeName(value)
    .split(" ")
    .filter((word) => word.length > 1 && !/^\d+$/.test(word) && !STOP_WORDS.has(word));
}

/**
 * How much of a Lesson title the file name carries: the share of the title's words found in the
 * name. A title word matches a name word that equals it or starts with it (plural/suffix forms).
 */
export function titleSimilarity(fileName: string, title: string): number {
  const titleWords = [...new Set(words(title))];
  if (titleWords.length === 0) return 0;
  const nameWords = new Set(words(fileName));
  if (nameWords.size === 0) return 0;
  let found = 0;
  for (const word of titleWords) {
    for (const candidate of nameWords) {
      if (candidate === word || (word.length >= 4 && candidate.startsWith(word)) || (candidate.length >= 4 && word.startsWith(candidate))) {
        found += 1;
        break;
      }
    }
  }
  return found / titleWords.length;
}

/** Sections with the Lessons a video can still be sent to: not archived, not mid-copy. */
export function eligibleCurriculum(sections: readonly MatchSection[]) {
  return sections.map((section) => ({
    section,
    lessons: (section.lessons ?? []).filter((lesson) => !lesson.archived && lesson.media_copy_state !== "PENDING"),
  }));
}

/** A title for a new Lesson from a file name: the name without its numbering and separators. */
export function suggestedTitle(fileName: string): string {
  const base = fileName.replace(/\.[a-z0-9]{2,4}$/i, "");
  const stripped = base
    .replace(/^\s*(?:s\s*)?\d{1,3}\s*[-_.\s]\s*(?:l\s*)?\d{0,3}\s*[-_.\s]*/i, "")
    .replace(/[_]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
  return stripped || base.trim();
}

function propose(file: MatchFile, curriculum: ReturnType<typeof eligibleCurriculum>) {
  const name = normalizeName(file.name);
  let best: { lessonID: string; score: number; reason: MatchReason } | null = null;

  // "02-03 chain rule", "2.3 ...", "s2l3", "s2 l3" — Section 2, Lesson 3, counted as the
  // Instructor sees them. Two numbers need a separator or the s/l letters: one digit run is never
  // split, so "12 chain rule", "101 ..." and "2024-05 ..." are not read as a position.
  const position = name.match(/^(\d{1,2}) (\d{1,2})\b/) ?? name.match(/\bs ?(\d{1,2}) ?l ?(\d{1,2})\b/);
  if (position) {
    const sectionNumber = Number(position[1]);
    const lessonNumber = Number(position[2]);
    const lesson = curriculum[sectionNumber - 1]?.lessons[lessonNumber - 1];
    if (lesson) best = { lessonID: lesson.id, score: 0.95, reason: { kind: "POSITION", section: sectionNumber, lesson: lessonNumber } };
  }

  // "L7 product rule", "lesson 7": the seventh Lesson of the course.
  if (!best) {
    const numbered = name.match(/\bl\s?(\d{1,3})\b/) ?? name.match(/\b(?:lesson|درس)\s?(\d{1,3})\b/);
    if (numbered) {
      const lessonNumber = Number(numbered[1]);
      const lesson = curriculum.flatMap((entry) => entry.lessons)[lessonNumber - 1];
      if (lesson) best = { lessonID: lesson.id, score: 0.8, reason: { kind: "NUMBER", lesson: lessonNumber } };
    }
  }

  // Title words. A clearly better title match beats a weaker numeric guess.
  for (const entry of curriculum) {
    for (const lesson of entry.lessons) {
      const similarity = Math.max(titleSimilarity(file.name, lesson.title_en), titleSimilarity(file.name, lesson.title_ar));
      const score = Math.min(0.92, similarity);
      if (score > 0 && (!best || score > best.score + 0.01)) {
        best = { lessonID: lesson.id, score, reason: { kind: "TITLE" } };
      }
    }
  }
  return best && best.score >= PROPOSAL_THRESHOLD ? best : null;
}

/**
 * The proposal for each file. A file with no proposal starts as a new Lesson in the last Section,
 * titled from its name — still unresolved until the Instructor confirms that title.
 */
export function matchFiles(files: readonly MatchFile[], sections: readonly MatchSection[]): MatchRow[] {
  const curriculum = eligibleCurriculum(sections);
  const lastSection = sections[sections.length - 1];
  return files.map((file) => {
    const proposal = propose(file, curriculum);
    if (proposal) {
      return {
        file,
        destination: { kind: "LESSON", lessonID: proposal.lessonID },
        proposedLessonID: proposal.lessonID,
        score: proposal.score,
        reason: proposal.reason,
      };
    }
    // The name fills the title in its own script; the other language is left for the Instructor.
    const title = suggestedTitle(file.name);
    const arabic = /[\u0600-\u06FF]/.test(title);
    return {
      file,
      destination: lastSection
        ? { kind: "NEW", sectionID: lastSection.id, titleAr: arabic ? title : "", titleEn: arabic ? "" : title }
        : { kind: "NONE" },
      proposedLessonID: null,
      score: 0,
      reason: null,
    };
  });
}

export type RowIssue = "UNMATCHED" | "DUPLICATE" | "IN_QUEUE" | "TITLE_MISSING" | "SECTION_MISSING" | "NOT_A_VIDEO" | "TOO_LARGE";

export type MatchCheck = {
  issues: RowIssue[][];
  /** Rows that need the Instructor before the batch can be confirmed. */
  unresolved: number;
  fills: number;
  replacements: number;
  newLessons: number;
  skipped: number;
  uploads: number;
  canConfirm: boolean;
};

export function checkMatches(
  rows: readonly MatchRow[],
  sections: readonly MatchSection[],
  limits: { contentTypes: readonly string[]; maxBytes: number },
  /** Lessons whose video is already in the upload queue; a second file for one must wait. */
  queued: ReadonlySet<string> = new Set(),
): MatchCheck {
  const lessons = new Map(eligibleCurriculum(sections).flatMap((entry) => entry.lessons.map((lesson) => [lesson.id, lesson] as const)));
  const sectionIDs = new Set(sections.map((section) => section.id));
  const targets = new Map<string, number>();
  for (const row of rows) {
    if (row.destination.kind === "LESSON") targets.set(row.destination.lessonID, (targets.get(row.destination.lessonID) ?? 0) + 1);
  }
  let fills = 0;
  let replacements = 0;
  let newLessons = 0;
  let skipped = 0;
  const issues = rows.map((row) => {
    const found: RowIssue[] = [];
    const destination = row.destination;
    if (destination.kind === "SKIP") {
      skipped += 1;
      return found;
    }
    if (!limits.contentTypes.includes(row.file.type)) found.push("NOT_A_VIDEO");
    if (row.file.size <= 0 || row.file.size > limits.maxBytes) found.push("TOO_LARGE");
    if (destination.kind === "NONE") found.push("UNMATCHED");
    if (destination.kind === "LESSON") {
      const lesson = lessons.get(destination.lessonID);
      if (!lesson) found.push("UNMATCHED");
      else if ((targets.get(destination.lessonID) ?? 0) > 1) found.push("DUPLICATE");
      else if (queued.has(destination.lessonID)) found.push("IN_QUEUE");
      else if (lesson.video_asset_version_id) replacements += 1;
      else fills += 1;
    }
    if (destination.kind === "NEW") {
      if (!sectionIDs.has(destination.sectionID)) found.push("SECTION_MISSING");
      if (destination.titleAr.trim() === "" || destination.titleEn.trim() === "") found.push("TITLE_MISSING");
      if (found.length === 0) newLessons += 1;
    }
    return found;
  });
  const unresolved = issues.filter((list) => list.length > 0).length;
  const uploads = rows.length - skipped;
  return { issues, unresolved, fills, replacements, newLessons, skipped, uploads, canConfirm: unresolved === 0 && uploads > 0 };
}
