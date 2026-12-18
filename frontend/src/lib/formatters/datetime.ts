import type { Locale } from "@/lib/i18n/config";

/** The documented platform fallback when a reader's timezone is not known. */
export const DISPLAY_TIME_ZONE = "Asia/Kuwait";

/**
 * The locale every rendered date is formatted under.
 *
 * Arabic UI writes every figure in Western digits (the Product Owner's direction at V3 P1, and what
 * the Admin date formatter in `lib/i18n/format` already did). Arabic's default numbering system in
 * `Intl` is Arabic-Indic, so it is overridden explicitly: without `-u-nu-latn` a learning card would
 * print its date and progress in Arabic-Indic digits beside a Western-digit count on the same card.
 */
export function formatterLocale(locale: Locale): string {
  return locale === "ar" ? "ar-u-nu-latn" : locale;
}

/**
 * One instant, written the way the product writes instants.
 *
 * This exists because it was not one way. The Student's access expiry, the Instructor's roster and
 * the Admin's price history each formatted a timestamp, and the price history did it with a bare
 * `toLocaleString("ar-KW")` — which meant the same instant appeared in Latin digits and in the
 * reader's own timezone on one Admin screen while appearing in Arabic-Indic digits and in Kuwait
 * time on the next. A date that changes its mind between two screens is a date an Administrator
 * cannot use to reconcile anything.
 */
export function formatTimestamp(
  value: string,
  locale: Locale,
  timeZone = DISPLAY_TIME_ZONE,
): string | null {
  const instant = new Date(value);
  if (!Number.isFinite(instant.getTime())) return null;
  return new Intl.DateTimeFormat(formatterLocale(locale), {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone,
  }).format(instant);
}

/**
 * When access ends, written as the day it was set for.
 *
 * An Admin sets access to end on a Kuwait calendar date, and the server stores the exclusive
 * boundary: the first instant of the *next* Kuwait day (`ConvertKuwaitDateToUTCBoundary`). Written
 * as an instant, access set for 30 June read "1 Jul 2027, 12:00 AM", a day later than the Admin
 * chose and than the Student can actually study. So a boundary that falls exactly on Kuwait
 * midnight is written as the last day of access, without a time ("30 Jun 2027", read with "Access
 * until"). Any other instant (an expiry moved to a moment, an older value) keeps its date and time,
 * because there the time is part of the answer.
 */
export function formatAccessEnd(value: string, locale: Locale, timeZone = DISPLAY_TIME_ZONE): string | null {
  const end = accessEndDay(value, timeZone);
  if (end === null) return null;
  if (end.lastDay === null) return formatTimestamp(value, locale, timeZone);
  return new Intl.DateTimeFormat(formatterLocale(locale), { dateStyle: "medium", timeZone }).format(end.lastDay);
}

/**
 * The rule `formatAccessEnd` applies, for surfaces that write dates in their own style (the Admin
 * screens, `lib/i18n/format`). `lastDay` is an instant inside the last day of access when `value`
 * is a day boundary in `timeZone`, and null when the value is some other instant, whose date and
 * time are both part of the answer. Null overall when `value` is not a readable instant.
 */
export function accessEndDay(
  value: string,
  timeZone = DISPLAY_TIME_ZONE,
): { instant: Date; lastDay: Date | null } | null {
  const instant = new Date(value);
  if (!Number.isFinite(instant.getTime())) return null;
  return { instant, lastDay: isMidnightIn(instant, timeZone) ? new Date(instant.getTime() - 1) : null };
}

function isMidnightIn(instant: Date, timeZone: string): boolean {
  if (instant.getUTCMilliseconds() !== 0) return false;
  const parts = new Intl.DateTimeFormat("en-US", {
    timeZone,
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  }).formatToParts(instant);
  const part = (type: string) => parts.find((p) => p.type === type)?.value;
  return part("hour") === "00" && part("minute") === "00" && part("second") === "00";
}
