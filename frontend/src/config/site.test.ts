import assert from "node:assert/strict";
import { test } from "node:test";
import { siteConfig } from "./site";

/**
 * With no `SITE_*` variable set, the site carries the defaults of
 * `specs/001-foundation-shell/data-model.md` ("Site configuration").
 */
test("the site identity defaults to the data-model values", () => {
  assert.equal(siteConfig.name, "موقع الشيخ أحمد بن علي الشيمي");
  assert.equal(siteConfig.sheikhName, "الشيخ أحمد بن علي الشيمي");
  assert.equal(siteConfig.sheikhShortName, "الشيخ الشيمي");
  assert.equal(siteConfig.mosqueLine, "دروس ومحاضرات مسجد الدفراوي");
});

test("a channel with no URL is hidden", () => {
  for (const channel of Object.values(siteConfig.channels)) {
    assert.equal(channel, null);
  }
});
