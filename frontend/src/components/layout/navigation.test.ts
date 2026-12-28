import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { test } from "node:test";
import {
  accountSection,
  answersSection,
  activeAdminItem,
  activeBottomItem,
  activeDesktopItem,
  adminItems,
  askSection,
  bottomItems,
  desktopItems,
  footerItems,
  isOpen,
  menuItems,
  openItems,
  settingsTabs,
  type Section,
} from "./navigation";

test("the lists have the prototype's lengths", () => {
  assert.equal(menuItems.length, 8);
  assert.equal(desktopItems.length, 6);
  assert.equal(bottomItems.length, 4);
  assert.equal(adminItems.length, 10);
});

/** Every list that shows links, and the single buttons. */
const everySection: Section[] = [...menuItems, ...desktopItems, ...bottomItems, ...footerItems, ...adminItems, accountSection, askSection, answersSection];

/** The addresses that have a `page.tsx` under src/app; a folder in round brackets is no part of the address. */
function builtRoutes(): Set<string> {
  const root = path.resolve(process.cwd(), "src/app");
  const files = fs.readdirSync(root, { recursive: true, encoding: "utf-8" }).filter((file) => path.basename(file) === "page.tsx");
  return new Set(files.map((file) => `/${path.dirname(file).split(path.sep).filter((part) => part !== "." && !part.startsWith("(")).join("/")}`));
}

test("an open section has its page, and one that waits for its feature has none", () => {
  const routes = builtRoutes();
  assert.ok(routes.has("/series") && routes.has("/admin/settings"), "the pages were not found");
  for (const { href, opensIn } of everySection) {
    // `/admin` is an address of its own: see the next test.
    if (href !== "/admin") assert.equal(routes.has(href), opensIn === undefined, href);
  }
});

test("/admin leads to السلاسل والدروس while the dashboard is not built", () => {
  const page = fs.readFileSync(path.resolve(process.cwd(), "src/app/admin/page.tsx"), "utf-8");
  const dashboard = adminItems.find((item) => item.href === "/admin")!;
  assert.equal(page.includes('redirect("/admin/series")'), dashboard.opensIn !== undefined);
  assert.ok(page.indexOf("await requireAdmin()") > 0 && page.indexOf("await requireAdmin()") < page.indexOf('redirect("/admin/series")'));
});

test("a section waits for the same feature in every list", () => {
  const byAddress = new Map<string, string | undefined>();
  for (const { href, opensIn } of everySection) {
    if (byAddress.has(href)) assert.equal(opensIn, byAddress.get(href), href);
    byAddress.set(href, opensIn);
  }
});

test("visitors and admins see the sections that are built, and no other", () => {
  const ids = (list: readonly (Section & { id: string })[]) => openItems(list).map((item) => item.id);
  assert.deepEqual(ids(menuItems), ["home", "series", "lectures", "qa", "schedule", "exams", "about", "search"]);
  assert.deepEqual(ids(desktopItems), ["home", "series", "lectures", "qa", "schedule", "about"]);
  assert.deepEqual(ids(bottomItems), ["home", "series", "ask", "search"]);
  assert.equal(isOpen(askSection), true);
  assert.equal(isOpen(accountSection), true);
  assert.equal(isOpen(answersSection), true);
  assert.deepEqual(ids(footerItems), ["series", "qa", "schedule", "privacy"]);
  assert.deepEqual(ids(adminItems), ["series", "import", "questions", "exams", "live", "settings"]);
  assert.deepEqual(ids(settingsTabs), ["general", "admins", "channels", "questions", "schedule"]);
});

test("the bottom navigation lights the item of contracts/ui-routes.md", () => {
  const expected: [string, string | null][] = [
    ["/", "home"],
    ["/series", "series"],
    ["/series/x", "series"],
    ["/lectures", "series"],
    ["/lectures/x", "series"],
    ["/category/x", "series"],
    ["/ask", "ask"],
    ["/qa", "ask"],
    ["/qa/7-x", "ask"],
    ["/search", "search"],
    ["/schedule", null],
    ["/about", null],
    ["/exams", null],
    ["/me", null],
    ["/seriesx", null],
  ];
  for (const [path, item] of expected) assert.equal(activeBottomItem(path), item, path);
});

test("the desktop header underlines one link or none", () => {
  assert.equal(activeDesktopItem("/"), "home");
  assert.equal(activeDesktopItem("/lectures"), "lectures");
  assert.equal(activeDesktopItem("/about"), "about");
  assert.equal(activeDesktopItem("/search"), null);
});

test("the admin sidebar lights the section of the path", () => {
  assert.equal(activeAdminItem("/admin"), "dashboard");
  assert.equal(activeAdminItem("/admin/settings"), "settings");
  assert.equal(activeAdminItem("/admin/series/42"), "series");
  // Standalone items are a tab of that section (spec 002).
  assert.equal(activeAdminItem("/admin/items/42"), "series");
  assert.equal(activeAdminItem("/admin/questions/42"), "questions");
  assert.equal(activeAdminItem("/admin/exams/42"), "exams");
  assert.equal(activeAdminItem("/admin/unknown"), null);
});
