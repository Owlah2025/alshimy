import assert from "node:assert/strict";
import { test } from "node:test";
import {
  activeAdminItem,
  activeBottomItem,
  activeDesktopItem,
  adminItems,
  bottomItems,
  desktopItems,
  menuItems,
} from "./navigation";

test("the lists have the prototype's lengths", () => {
  assert.equal(menuItems.length, 8);
  assert.equal(desktopItems.length, 6);
  assert.equal(bottomItems.length, 4);
  assert.equal(adminItems.length, 10);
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
  assert.equal(activeAdminItem("/admin/unknown"), null);
});
