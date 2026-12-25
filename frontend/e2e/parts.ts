import { expect, type Page } from "@playwright/test";

/** The part that a request to storage sends, or null for any other address. */
export const partOf = (url: string): string | null => new URL(url).searchParams.get("partNumber");

/**
 * Chooses a file again, and gives the parts of it that storage holds by then. What a page heard is not enough: a part can
 * arrive, and its answer be lost with the line or with the tab.
 */
export async function heldWhenChosenAgain(page: Page, choose: () => Promise<void>): Promise<string[]> {
  const opened = page.waitForResponse(
    (response) => response.request().method() === "POST" && new URL(response.url()).pathname.endsWith("/admin/uploads"),
  );
  await choose();
  const { parts } = (await (await opened).json()) as { parts: { part_number: number }[] };
  return parts.map((part) => String(part.part_number));
}

/** Storage still had every part that the first tab was answered for, and the second tab sent each of the others, once. */
export function expectNoPartTwice(count: number, { first, held, second }: Record<"first" | "held" | "second", string[]>): void {
  const inOrder = (parts: string[]) => [...parts].sort((a, b) => Number(a) - Number(b));
  expect(new Set(first).size, "the first tab sent a part twice").toBe(first.length);
  expect(held).toEqual(expect.arrayContaining(first));
  expect(second.length, "nothing was left for the second tab").toBeGreaterThan(0);
  expect(inOrder([...held, ...second])).toEqual(Array.from({ length: count }, (_, index) => String(index + 1)));
}
