import type { Page } from "@playwright/test";
import { readPage } from "../test";

/** What more than one kind of picture needs on its way (open-page.ts, questions.ts). */

/** Until everything that opens has opened. Without it two runs gave different bytes, for a menu and for a window. */
export async function animationsOver(page: Page): Promise<void> {
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((animation) => animation.effect?.getComputedTiming().endTime !== Infinity)
        .map((animation) => animation.finished.catch(() => undefined)),
    ),
  );
}

/**
 * Changes what the server says for the pages that are opened inside the site, before the browser gets it. Such an answer comes
 * in rows. Only those with all of these words are read, and of them only those that hold a part of the page: others name a file.
 */
export async function writeOver(page: Page, address: RegExp, words: string[], write: (content: unknown) => void): Promise<void> {
  await page.route(address, async (route) => {
    const response = await readPage(route);
    const rows = (await response.text()).split("\n").map((row) => {
      if (!/^[0-9a-f]+:[[{]/.test(row) || !words.every((word) => row.includes(word))) return row;
      const start = row.indexOf(":") + 1;
      const content: unknown = JSON.parse(row.slice(start));
      write(content);
      return row.slice(0, start) + JSON.stringify(content);
    });
    await route.fulfill({ response, body: rows.join("\n") });
  });
}

/** Opens one page from another, as a link inside the site does. */
export async function goInside(page: Page, from: string, to: string): Promise<void> {
  await page.goto(from, { waitUntil: "networkidle" });
  await page.evaluate((path) => (window as unknown as { next: { router: { push(path: string): void } } }).next.router.push(path), to);
}
