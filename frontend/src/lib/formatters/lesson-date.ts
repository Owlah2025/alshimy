/**
 * The day of a lesson. It is a calendar date without a time («2026-12-02»), so it is read as its
 * three numbers and never moved to another time zone, where it could become the day before
 * (spec 003, research R14).
 */
const MONTHS = [
  "يناير", "فبراير", "مارس", "أبريل", "مايو", "يونيو",
  "يوليو", "أغسطس", "سبتمبر", "أكتوبر", "نوفمبر", "ديسمبر",
];

function parts(date: string): [year: number, month: number, day: number] {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  const month = Number(match?.[2]);
  if (!match || month < 1 || month > 12) throw new Error(`"${date}" is not a lesson date.`);
  return [Number(match[1]), month, Number(match[3])];
}

/** «12 مارس 2026», as a lesson's own page writes it. */
export function formatFullDate(date: string): string {
  const [year, month, day] = parts(date);
  return `${day} ${MONTHS[month - 1]} ${year}`;
}

/** «2 ديسمبر», as lists write it, with the year when it is not the year of `today`. */
export function formatLessonDate(date: string, today: string): string {
  const [year, month, day] = parts(date);
  return year === parts(today)[0] ? `${day} ${MONTHS[month - 1]}` : formatFullDate(date);
}

/** The number of the day in the calendar, for counting days between two dates. */
export function dayNumber(date: string): number {
  const [year, month, day] = parts(date);
  return Date.UTC(year, month - 1, day) / 86_400_000;
}
