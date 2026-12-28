import { dayNumber, formatFullDate, formatLessonDate } from "./lesson-date";

const cairoDate = new Intl.DateTimeFormat("en-CA", {
  timeZone: "Africa/Cairo",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
});

/** Today's date where the lessons are given: «2026-12-22». */
export function todayInCairo(now: Date = new Date()): string {
  return cairoDate.format(now);
}

const cairoClock = new Intl.DateTimeFormat("ar-u-nu-latn", {
  timeZone: "Africa/Cairo",
  hour: "numeric",
  minute: "2-digit",
  hour12: true,
});

/** An hour of the day where the admins are: «10:00 ص». */
export function clockInCairo(time: Date): string {
  return cairoClock.format(time);
}

const cairoWeekday = new Intl.DateTimeFormat("ar-u-nu-latn", { timeZone: "Africa/Cairo", weekday: "long" });

/** The day it is where the admins are, whole: «الجمعة 18 ديسمبر 2026». */
export function wholeDayInCairo(now: Date): string {
  return `${cairoWeekday.format(now)} ${formatFullDate(todayInCairo(now))}`;
}

/**
 * How long ago a lesson was given: «اليوم», «أمس», «منذ يومين», «منذ 5 أيام», «منذ أسبوع»; after ten
 * days, its date. Written on the server and sent as text: the browser would give another answer
 * across midnight (spec 003, research R14).
 */
export function relativeDay(date: string, today: string): string {
  const days = dayNumber(today) - dayNumber(date);
  if (days < 0 || days > 10) return formatLessonDate(date, today);
  if (days === 0) return "اليوم";
  if (days === 1) return "أمس";
  if (days === 2) return "منذ يومين";
  if (days === 7) return "منذ أسبوع";
  return `منذ ${days} أيام`;
}
