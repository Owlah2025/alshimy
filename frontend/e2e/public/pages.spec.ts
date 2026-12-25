import fs from "node:fs";
import path from "node:path";
import { PUBLIC_PAGES, STUDENT_PAGES, UNKNOWN_TRACK } from "./pages";
import { expect, test } from "./test";

const group = path.join(__dirname, "..", "..", "src", "app", "(public)");

test("the list of public pages is the list of files", () => {
  const files = fs.readdirSync(group, { recursive: true, encoding: "utf-8" }).filter((file) => path.basename(file) === "page.tsx");
  expect([...PUBLIC_PAGES.map((page) => page.file), ...STUDENT_PAGES].sort()).toEqual(files.map((file) => file.split(path.sep).join("/")).sort());
});

for (const { path: address, title } of PUBLIC_PAGES) {
  test(`${address} answers with its title`, async ({ page }) => {
    const response = await page.goto(address);
    expect(response?.status()).toBe(200);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
    // One address for search engines, its own; the search, the refusal and a private link are not for them.
    const hidden = page.locator('meta[name="robots"][content*="noindex"]');
    const canonical = page.locator('link[rel="canonical"]');
    if (["/search", "/not-allowed", UNKNOWN_TRACK].includes(address)) await expect(hidden).toHaveCount(1);
    else await expect(canonical).toHaveAttribute("href", new RegExp(`^https?://[^/]+${address === "/" ? "/?" : encodeURI(address)}$`));
  });
}

test("a filter is not in a list's address", async ({ page }) => {
  const canonical = async (address: string) => {
    await page.goto(address);
    return new URL((await page.locator('link[rel="canonical"]').getAttribute("href"))!).pathname;
  };
  expect(await canonical("/series?status=ongoing&sort=title")).toBe("/series");
  expect(await canonical("/lectures?type=sermon")).toBe("/lectures");
});
