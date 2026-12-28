/**
 * Dates, written the way the site writes them: Arabic words with Western digits (`DESIGN_SYSTEM.md`
 * §1, "Numerals: Western 0–9"). Arabic's default numbering system in `Intl` is Arabic-Indic, so it
 * is overridden explicitly.
 */
const dateFormatter = new Intl.DateTimeFormat("ar-u-nu-latn", { dateStyle: "medium" });

const momentFormatter = new Intl.DateTimeFormat("ar-u-nu-latn", { dateStyle: "medium", timeStyle: "short", timeZone: "Africa/Cairo" });

/** A day and the time in Cairo, where the mosque and its admins are. */
export function formatMoment(value: string): string {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? "—" : momentFormatter.format(parsed);
}

const dayFormatter = new Intl.DateTimeFormat("ar-u-nu-latn", { day: "numeric", month: "long", timeZone: "Africa/Cairo" });

/** «23 يناير», for a day within the next or the last year. Takes a moment, or a date as Cairo has it. */
export function formatDay(value: string): string {
  // Noon in UTC is the same day in Cairo, in summer and in winter.
  const parsed = new Date(/^\d{4}-\d{2}-\d{2}$/.test(value) ? `${value}T12:00:00Z` : value);
  return Number.isNaN(parsed.getTime()) ? "—" : dayFormatter.format(parsed);
}

/** A day. A value the browser cannot read is written as a dash, never as "Invalid Date". */
export function formatDate(value: string): string {
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return "—";
  return dateFormatter.format(parsed);
}

const cairoDateFormatter = new Intl.DateTimeFormat("ar-u-nu-latn", { dateStyle: "medium", timeZone: "Africa/Cairo" });

/** The day of a moment with its year, as Cairo has it: a server and a phone write the same. */
export function formatCairoDate(value: string): string {
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? "—" : cairoDateFormatter.format(parsed);
}
