import { trimEmail } from "../identity/validation";

/** How the names of the common mail services are mistyped (D3). A fixed list: nothing is guessed. */
const SLIPS: Record<string, readonly string[]> = {
  "gmail.com": [
    "gmial.com", "gmai.com", "gamil.com", "gmal.com", "gmil.com", "gmaill.com", "gmaul.com", "gnail.com", "gimail.com", "ggmail.com",
    "gmail.con", "gmail.co", "gmail.cm", "gmail.om", "gmail.comm", "gmail.vom", "gmail.net",
  ],
  "hotmail.com": ["hotmial.com", "hotmal.com", "hotmai.com", "hotmil.com", "hotmaill.com", "homail.com", "hotnail.com", "hotmail.con", "hotmail.co", "hotmail.cm"],
  "yahoo.com": ["yaho.com", "yahho.com", "yahooo.com", "yhoo.com", "yhaoo.com", "yaoo.com", "yahoo.con", "yahoo.co", "yahoo.cm"],
  "outlook.com": ["outlok.com", "outloo.com", "outlock.com", "oulook.com", "outllook.com", "outlook.con", "outlook.co", "outlook.cm"],
  "icloud.com": ["iclod.com", "icoud.com", "iclould.com", "icluod.com", "icloude.com", "icloud.con", "icloud.co", "icloud.cm"],
};

const meant = new Map(Object.entries(SLIPS).flatMap(([right, slips]) => slips.map((slip) => [slip, right] as const)));

/** The address that was probably meant, or null. An answer that goes to a stranger is what this is against. */
export function slipIn(typed: string): string | null {
  const parts = trimEmail(typed).split("@");
  if (parts.length !== 2 || parts[0] === "") return null;
  const right = meant.get(parts[1].toLowerCase());
  return right === undefined ? null : `${parts[0]}@${right}`;
}
