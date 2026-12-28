/** The twin of `backend/internal/identity/full_name.go`, which decides (BR-A2). Both read one table in their tests. */
export type NameMistake = "TOO_FEW_WORDS" | "LETTERS_ONLY" | "TOO_SHORT" | "TOO_LONG";

export const NAME_WORDS = 3;
const NAME_MIN = 6;
export const NAME_MAX = 60;

/** A letter on its own, with چ and ڤ of Egyptian names, and without the stretch, vowel signs and digits. */
const letters = /^(?:(?!\u0640)[\u0620-\u06D3](?<=\p{L}))+$/u;

const wordsOf = (typed: string) =>
  typed
    .replace(/\p{Cf}/gu, "")
    .split(/[\s\u0085]+/)
    .filter(Boolean);

/** The name without double spaces and without the marks that nobody sees. */
export function cleanName(typed: string): string {
  return wordsOf(typed).join(" ");
}

export function nameWords(typed: string): number {
  return wordsOf(typed).length;
}

/** How a page greets somebody. «عبد», «أبو» and the like are no name without the word after them. */
export function firstName(name: string): string {
  const words = wordsOf(name);
  return words.slice(0, /^(?:عبد|أبو|ابو|أم|ام)$/.test(words[0] ?? "") ? 2 : 1).join(" ");
}

/** Whether only vowel signs and stretched letters are in the way: the page says that, and not "Arabic letters". */
export function onlyMarks(typed: string): boolean {
  return nameMistake(typed) === "LETTERS_ONLY" && nameMistake(typed.replace(/[\p{M}\u0640]/gu, "")) !== "LETTERS_ONLY";
}

export function nameMistake(typed: string): NameMistake | null {
  const words = wordsOf(typed);
  if (!words.every((word) => letters.test(word))) return "LETTERS_ONLY";
  if (words.length < NAME_WORDS) return "TOO_FEW_WORDS";
  const length = words.join(" ").length;
  if (length < NAME_MIN) return "TOO_SHORT";
  return length > NAME_MAX ? "TOO_LONG" : null;
}
