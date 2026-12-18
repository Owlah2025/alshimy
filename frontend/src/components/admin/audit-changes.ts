import { formatFils } from "../../lib/formatters/currency";
import { formatAccessEndDate } from "../../lib/i18n/format";

/** The catalogue things an event is about, as the server resolved them at read time. */
export type AuditEventContext = {
  course?: { id: string; title_ar: string; title_en: string };
  lesson?: { id: string; title_ar: string; title_en: string };
  sections?: Record<string, { title_ar: string; title_en: string }>;
  institution?: { id: string; title_ar: string; title_en: string };
  subject?: { id: string; title_ar: string; title_en: string; code?: string };
};

export type AuditChangeLabels = {
  price: string;
  sectionPrice: string;
  offerPrice: string;
  regularPrice: string;
  accessEnds: string;
  defaultAccessEnds: string;
  section: string;
  none: string;
  unknownSection: string;
};

/** One "what changed" line: a named value, before and after. */
export type AuditChange = { label: string; before: string; after: string };

type Pair = {
  label: keyof Omit<AuditChangeLabels, "none" | "unknownSection" | "sectionPrice">;
  before: string;
  after: string;
  kind: "fils" | "date" | "section";
};

/**
 * The before/after pairs the product's audit events carry (D-119 Activity Center). Only these are
 * shown: every value here is something an Admin reconciles against, written as money, a date or a
 * Section name. Other metadata stays out of the row — identifiers and internal states are not
 * something an Admin can act on.
 */
const PAIRS: readonly Pair[] = [
  { label: "price", before: "old_value_minor_units", after: "new_value_minor_units", kind: "fils" },
  { label: "offerPrice", before: "old_offer_price_minor_units", after: "offer_price_minor_units", kind: "fils" },
  { label: "regularPrice", before: "old_regular_minor_units", after: "regular_minor_units", kind: "fils" },
  { label: "offerPrice", before: "old_offer_minor_units", after: "offer_minor_units", kind: "fils" },
  { label: "accessEnds", before: "old_access_ends_at", after: "new_access_ends_at", kind: "date" },
  { label: "defaultAccessEnds", before: "old_default_access_ends_at", after: "new_default_access_ends_at", kind: "date" },
  { label: "section", before: "from_section_id", after: "to_section_id", kind: "section" },
];

export function localizedTitle(entity: { title_ar: string; title_en: string } | undefined, locale: "ar" | "en"): string {
  if (!entity) return "";
  return (locale === "ar" ? entity.title_ar : entity.title_en) || entity.title_en || entity.title_ar;
}

function present(value: unknown, kind: Pair["kind"], locale: "ar" | "en", labels: AuditChangeLabels, context?: AuditEventContext): string | null {
  if (value === null || value === undefined || value === "") return labels.none;
  if (kind === "fils") return typeof value === "number" && Number.isFinite(value) ? formatFils(value, locale) : null;
  if (kind === "date") {
    if (typeof value !== "string") return null;
    // Every date pair here is an access end, stored as the exclusive Kuwait-day boundary: written
    // the way the entitlement screens and the Student write it, as the last day of access.
    const text = formatAccessEndDate(value, locale);
    return text === "—" ? null : text;
  }
  if (typeof value !== "string") return null;
  return localizedTitle(context?.sections?.[value], locale) || labels.unknownSection;
}

/** The changes an event records, in reading order; a pair that did not change is left out. */
export function auditChanges(
  metadata: Record<string, unknown> | null | undefined,
  context: AuditEventContext | undefined,
  locale: "ar" | "en",
  labels: AuditChangeLabels,
  targetType = "",
): AuditChange[] {
  if (!metadata) return [];
  const changes: AuditChange[] = [];
  for (const pair of PAIRS) {
    if (!(pair.before in metadata) && !(pair.after in metadata)) continue;
    const before = present(metadata[pair.before], pair.kind, locale, labels, context);
    const after = present(metadata[pair.after], pair.kind, locale, labels, context);
    if (before === null || after === null || before === after) continue;
    // A Section's price is written with the same keys as the Course's; the target says which.
    const label = pair.label === "price" && targetType === "SECTION" ? labels.sectionPrice : labels[pair.label];
    changes.push({ label, before, after });
  }
  return changes;
}
