import assert from "node:assert/strict";
import { test } from "node:test";
import { siteConfig, siteFromSettings } from "./site";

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

test("the stored settings replace the defaults, and a removed link stays hidden", () => {
  const site = siteFromSettings({
    site_name: "اسم آخر",
    sheikh_name: "شيخ آخر",
    sheikh_short_name: "  ",
    mosque_line: "مسجد آخر",
    mosque_name: null,
    youtube_url: "https://www.youtube.com/@example",
    facebook_url: null,
    telegram_url: null,
    telegram_bot_url: null,
  });
  assert.equal(site.name, "اسم آخر");
  assert.equal(site.sheikhName, "شيخ آخر");
  assert.equal(site.sheikhShortName, siteConfig.sheikhShortName);
  assert.equal(site.mosqueLine, "مسجد آخر");
  assert.equal(site.mosqueName, null);
  assert.equal(site.url, siteConfig.url);
  assert.deepEqual(site.channels, { youtube: "https://www.youtube.com/@example", facebook: null, telegram: null, telegramBot: null });
});
