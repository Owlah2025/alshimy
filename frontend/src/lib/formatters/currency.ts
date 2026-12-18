/**
 * The price, split into the parts a premium price row wants to weight differently.
 *
 * The amount and the unit are returned separately so a surface can set "12.500" large and "KWD"
 * quiet without re-deriving the KWD-from-fils arithmetic or the Arabic unit. `formatFils` remains
 * the single flat string for everywhere that just needs the price in one span.
 */
export type FilsParts =
  | { priced: true; amount: string; unit: string }
  | { priced: false; label: string };

export function formatFilsParts(
  fils: number | null | undefined,
  locale: "ar" | "en",
): FilsParts {
  if (fils === null || fils === undefined) {
    return { priced: false, label: locale === "ar" ? "غير مخصص" : "Unpriced" };
  }
  return {
    priced: true,
    amount: (fils / 1000).toFixed(3),
    unit: locale === "ar" ? "د.ك" : "KWD",
  };
}

export function formatFils(
  fils: number | null | undefined,
  locale: "ar" | "en",
): string {
  const parts = formatFilsParts(fils, locale);
  return parts.priced ? `${parts.amount} ${parts.unit}` : parts.label;
}

/** The editable form of a price: "30.000" for 30000 fils, "" when unpriced. */
export function filsToKwdInput(fils: number | null | undefined): string {
  return fils === null || fils === undefined ? "" : (fils / 1000).toFixed(3);
}

/**
 * Parses a typed KWD amount into integer fils, or null when it is not one.
 *
 * Accepts up to three decimals, Western or Arabic-Indic digits, and "." or the Arabic decimal
 * separator (U+066B) for the decimal point. A comma is refused: "1,500" could mean fifteen hundred or
 * one and a half, and a price must never be guessed. Never goes through floating point: "8.1" is
 * 8100 fils exactly.
 */
export function parseKwdToFils(input: string): number | null {
  const normalised = input
    .trim()
    .replace(/[\u0660-\u0669]/g, (digit) => String(digit.charCodeAt(0) - 0x0660))
    .replace(/\u066B/g, ".");
  const match = /^(\d{1,7})(?:\.(\d{1,3}))?$/.exec(normalised);
  if (!match) return null;
  const whole = Number.parseInt(match[1], 10);
  const fraction = Number.parseInt((match[2] ?? "").padEnd(3, "0"), 10);
  return whole * 1000 + fraction;
}
