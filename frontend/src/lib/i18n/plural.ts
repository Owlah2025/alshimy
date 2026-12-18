/**
 * The word that goes after a count, in the grammatical form the count asks for.
 *
 * English has one and other; Arabic also distinguishes two, few (3–10) and many (11–99). A form a
 * language does not use falls back to `other`, so every dictionary only spells out what it needs.
 */
export type PluralForms = {
  one: string;
  other: string;
  two?: string;
  few?: string;
  many?: string;
  zero?: string;
};

export function pluralUnit(count: number, locale: "ar" | "en", forms: PluralForms): string {
  const category = new Intl.PluralRules(locale).select(count) as keyof PluralForms;
  return forms[category] ?? forms.other;
}
