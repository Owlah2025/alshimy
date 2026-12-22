import fs from "node:fs";
import path from "node:path";
import { PUBLIC_PAGES } from "./pages";
import { expect, test } from "./test";

const group = path.join(__dirname, "..", "..", "src", "app", "(public)");

test("the list of public pages is the list of files", () => {
  const files = fs.readdirSync(group, { recursive: true, encoding: "utf-8" }).filter((file) => path.basename(file) === "page.tsx");
  expect(PUBLIC_PAGES.map((page) => page.file).sort()).toEqual(files.map((file) => file.split(path.sep).join("/")).sort());
});

for (const { path: address, title } of PUBLIC_PAGES) {
  test(`${address} answers with its title`, async ({ page }) => {
    const response = await page.goto(address);
    expect(response?.status()).toBe(200);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
  });
}
