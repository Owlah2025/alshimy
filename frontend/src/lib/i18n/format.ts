import { accessEndDay, DISPLAY_TIME_ZONE } from "../formatters/datetime";

/**
 * Dates, said the way each locale says them.
 *
 * Three surfaces had grown their own version of this — the review queue and the Courses directory
 * called `toLocaleDateString(locale)` inline, the reports workspace kept a private `Intl` formatter
 * with a different style — so the same timestamp read three different ways depending on which Admin
 * screen you were on.
 *
 * `numberingSystem: "latn"` is deliberate. Arabic's default numbering system in `Intl` is
 * Eastern Arabic numerals, and an operational screen mixes dates with email addresses, counts and
 * identifiers that are all Latin digits; switching numeral systems mid-row is a legibility cost the
 * product does not need to pay. Kuwaiti interfaces overwhelmingly use Latin digits already.
 */
const formatters = new Map<string, Intl.DateTimeFormat>();

function formatter(locale: "ar" | "en", style: "date" | "dateTime"): Intl.DateTimeFormat {
  const key = `${locale}:${style}`;
  const existing = formatters.get(key);
  if (existing) return existing;
  const created = new Intl.DateTimeFormat(locale === "ar" ? "ar-KW" : "en-GB", {
    dateStyle: "medium",
    ...(style === "dateTime" ? { timeStyle: "short" as const } : {}),
    numberingSystem: "latn",
  });
  formatters.set(key, created);
  return created;
}

/** A day. Use where the time of day is not part of what the reader is deciding. */
export function formatDate(value: string, locale: "ar" | "en"): string {
  const parsed = new Date(value);
  // A timestamp the server did not send, or sent in a shape this browser cannot read, is not worth
  // rendering as "Invalid Date" in the middle of a table.
  if (Number.isNaN(parsed.getTime())) return "—";
  return formatter(locale, "date").format(parsed);
}

/** A day and a time, for surfaces where the ordering within a day matters. */
export function formatDateTime(value: string, locale: "ar" | "en"): string {
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return "—";
  return formatter(locale, "dateTime").format(parsed);
}

const accessEndFormatters = new Map<string, Intl.DateTimeFormat>();

/**
 * When access ends, on an Admin screen.
 *
 * Same style as `formatDate`/`formatDateTime`, but always in Kuwait time, because the value is the
 * boundary of a Kuwait calendar day the Admin chose. A boundary is written as the last day of
 * access, without a time ("30 Jun 2027", not "1 Jul 2027, 00:00"), exactly as the Student and the
 * Instructor read it (`formatAccessEnd`); any other instant keeps its date and time.
 */
export function formatAccessEndDate(value: string, locale: "ar" | "en"): string {
  const end = accessEndDay(value);
  if (end === null) return "—";
  const style = end.lastDay === null ? "dateTime" : "date";
  const key = `${locale}:${style}`;
  let created = accessEndFormatters.get(key);
  if (!created) {
    created = new Intl.DateTimeFormat(locale === "ar" ? "ar-KW" : "en-GB", {
      dateStyle: "medium",
      ...(style === "dateTime" ? { timeStyle: "short" as const } : {}),
      numberingSystem: "latn",
      timeZone: DISPLAY_TIME_ZONE,
    });
    accessEndFormatters.set(key, created);
  }
  return created.format(end.lastDay ?? end.instant);
}
