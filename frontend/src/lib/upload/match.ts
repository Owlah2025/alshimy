/**
 * Which lesson each dropped recording belongs to (US3, research R10): the last run of digits in the
 * file's name, without its extension, is the lesson's number.
 */

export type MatchLesson = { id: string; number: number | null; audio: unknown };

/** What the admin sees beside a file before anything is uploaded. */
export type MatchState = "matched" | "replace" | "unmatched" | "conflict" | "skipped";

/** Arabic-Indic and Persian digits as Western ones. */
export function westernDigits(value: string): string {
  return value
    .replace(/[٠-٩]/g, (digit) => String(digit.charCodeAt(0) - 0x660))
    .replace(/[۰-۹]/g, (digit) => String(digit.charCodeAt(0) - 0x6f0));
}

/** The last number in a file's name, or null when it has none. */
export function numberInName(filename: string): number | null {
  // The 3 of «.mp3» is not a lesson, nor is that of «07.mp3.mp3».
  const name = westernDigits(filename.replace(/(\.mp3)+$/i, "").replace(/\.[a-z][a-z0-9]{1,4}$/i, ""));
  const last = name.match(/\d+/g)?.at(-1);
  return last === undefined ? null : Number(last);
}

/** The lesson a file is proposed for, or null when its name has no number or no lesson has it. */
export function lessonForName<T extends MatchLesson>(filename: string, lessons: T[]): T | null {
  const number = numberInName(filename);
  return number === null ? null : (lessons.find((lesson) => lesson.number === number) ?? null);
}

/**
 * The state of every row, given the lesson each one is set to (`null`: none) and whether the admin
 * skipped it. Two rows on one lesson are both in conflict until one of them moves or is skipped.
 */
export function matchStates(rows: { lessonID: string | null; skipped: boolean }[], lessons: MatchLesson[]): MatchState[] {
  const wanted = new Map<string, number>();
  for (const row of rows) {
    if (row.lessonID && !row.skipped) wanted.set(row.lessonID, (wanted.get(row.lessonID) ?? 0) + 1);
  }
  return rows.map((row) => {
    if (row.skipped) return "skipped";
    const lesson = lessons.find((candidate) => candidate.id === row.lessonID);
    if (!lesson) return "unmatched";
    if ((wanted.get(lesson.id) ?? 0) > 1) return "conflict";
    return lesson.audio ? "replace" : "matched";
  });
}

/** Runs `work` over the items with at most `limit` at once. `work` handles its own failures. */
export async function inParallel<T>(items: T[], limit: number, work: (item: T) => Promise<void>): Promise<void> {
  const queue = [...items];
  await Promise.all(
    Array.from({ length: Math.min(limit, queue.length) }, async () => {
      for (let item = queue.shift(); item !== undefined; item = queue.shift()) await work(item);
    }),
  );
}
