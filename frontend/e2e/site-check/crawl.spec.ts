import { expect, test } from "../test";
import { startBrokenSite } from "./broken-site";
import { crawl } from "./crawl";

test("each rule of the site check finds its one mistake on a broken site", async () => {
  const { site, media, asked, stop } = await startBrokenSite();
  try {
    const { problems } = await crawl({ site, media, pauseMs: 0 });
    expect(problems.sort((a, b) => a.rule.localeCompare(b.rule))).toEqual([
      { rule: "coming-soon", page: `${site}/series?page=2`, found: 'data-testid="coming-soon"' },
      { rule: "dead-link", page: `${site}/`, found: `${site}/gone (404)` },
      { rule: "development-address", page: `${site}/schedule`, found: "http://minio:9000/a" },
      { rule: "file-elsewhere", page: `${site}/about`, found: `${site}/cover.jpg` },
      { rule: "placeholder", page: `${site}/series`, found: "[اسم المسجد]" },
      { rule: "test-domain", page: `${site}/lectures`, found: "https://facebook.example.com/sheikh" },
    ]);
    // It only reads, and opens each address once.
    expect(asked.filter((line) => !line.startsWith("GET "))).toEqual([]);
    expect(new Set(asked).size).toBe(asked.length);
    expect(asked).toContain("GET /files/lesson.mp3");
  } finally {
    await stop();
  }
});

test("the site check asks at most five times a second", async () => {
  const { site, media, asked, stop } = await startBrokenSite();
  try {
    const start = Date.now();
    await crawl({ site, media });
    expect(Date.now() - start).toBeGreaterThanOrEqual((asked.length - 1) * 200 - 50);
  } finally {
    await stop();
  }
});
