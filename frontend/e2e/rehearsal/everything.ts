import fs from "fs";
import path from "path";
import { expect, type APIRequestContext } from "@playwright/test";

/** What the searches over everything share: of 006 (`question.spec.ts`) and of 007 (`accounts.spec.ts`). */

/** Does something at the Telegram of the made-up world, or reads a chat there. */
export async function telegram(order: Record<string, unknown>): Promise<{ text?: string; button_url?: string }[]> {
  const answer = await fetch("https://api.telegram.org/do", { method: "POST", body: JSON.stringify(order) });
  const text = await answer.text();
  expect(answer.ok, text).toBe(true);
  return text ? JSON.parse(text) : [];
}

/** Where one of the words may be read, and why. Everywhere else none may. */
export type Allowed = { place: RegExp; words: string[]; because: string };

export type Read = { address: string; status: number; text: string };

const adminPage = (address: string) => /^\/admin(\/|$)/.test(address);

/**
 * Reads with GET, slowly enough for the limits of the site. Each page of the panel asks the API who reads it, and one
 * session may ask that 30 times a minute.
 */
export async function readAll(who: APIRequestContext, addresses: string[], headers: Record<string, string> = {}): Promise<Read[]> {
  const read: Read[] = [];
  for (const address of addresses) {
    await new Promise((done) => setTimeout(done, adminPage(address) ? 3_000 : 200));
    const response = await who.get(address, { headers });
    // The bytes of a recording as well.
    read.push({ address, status: response.status(), text: (await response.body()).toString("utf-8") });
  }
  return read;
}

/** The address of each page in `src/app`. One with a part that changes needs an example here. */
export function pages(examples: Record<string, string[]>): string[] {
  const app = path.join(__dirname, "../../src/app");
  const files = fs.readdirSync(app, { recursive: true, encoding: "utf-8" }).filter((file) => path.basename(file) === "page.tsx");
  const templates = files.map((file) => `/${path.dirname(file).split(path.sep).filter((part) => part !== "." && !/^\(.+\)$/.test(part)).join("/")}`);
  return addressesOf(templates, "[", examples);
}

/** The address of each GET in the list of routes of 001, which a test of the API keeps true. */
export function routes(examples: Record<string, string[]>): string[] {
  const contract = fs.readFileSync(path.join(__dirname, "../../../specs/001-foundation-shell/contracts/http-api.md"), "utf-8");
  return addressesOf([...contract.matchAll(/^GET (\/\S+)$/gm)].map((found) => found[1]), ":", examples);
}

function addressesOf(templates: string[], mark: string, examples: Record<string, string[]>): string[] {
  expect(templates.length, "a list that is almost empty proves nothing").toBeGreaterThan(25);
  expect(Object.keys(examples).filter((example) => !templates.includes(example)), "examples of what is not there").toEqual([]);
  return templates.flatMap((template) => {
    const known = examples[template] ?? (template.includes(mark) ? [] : [template]);
    expect(known.length, `${template} needs an example`).toBeGreaterThan(0);
    return known;
  });
}

/** Each word that stands where it may not. */
export function found(read: Read[], words: string[], allowed: Allowed[]): string[] {
  return read.flatMap(({ address, text }) =>
    words
      .filter((word) => text.toLowerCase().includes(word.toLowerCase()))
      .filter((word) => !allowed.some(({ place, words: may }) => place.test(address) && may.includes(word)))
      .map((word) => `${word} in ${address}`),
  );
}
