/**
 * Dates, written the way the site writes them: Arabic words with Western digits (`DESIGN_SYSTEM.md`
 * §1, "Numerals: Western 0–9"). Arabic's default numbering system in `Intl` is Arabic-Indic, so it
 * is overridden explicitly.
 */
const dateFormatter = new Intl.DateTimeFormat("ar-u-nu-latn", { dateStyle: "medium" });

/** A day. A value the browser cannot read is written as a dash, never as "Invalid Date". */
export function formatDate(value: string): string {
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return "—";
  return dateFormatter.format(parsed);
}
