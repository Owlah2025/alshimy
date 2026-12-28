import { frontendOrigin } from "../../src/lib/api/e2e-ports";
import { SEEDED_ANSWER } from "../public/pages";
import { expect, test } from "../test";
import { crawl } from "./crawl";

/**
 * The site check (spec 009, FR-011, SC-002). `ALSHIMY_E2E_EXTERNAL_ORIGIN=https://… npm run site-check` reads
 * that site, with its files at `media.` before its name or at `SITE_CHECK_MEDIA_ORIGIN`. Without an
 * address it is a test of the public pages, and reads the site of that run, whose settings are made up.
 */
const external = process.env.ALSHIMY_E2E_EXTERNAL_ORIGIN;
const SEEDED_HOSTS = ["youtube", "facebook", "telegram", "maps"].map((name) => `${name}.example.com`);

test("the site has no dead link, no placeholder and no address of a test", async () => {
  test.setTimeout(30 * 60_000);
  const site = frontendOrigin();
  const media = external
    ? (process.env.SITE_CHECK_MEDIA_ORIGIN ?? `https://media.${new URL(site).host}`)
    : process.env.PUBLIC_MEDIA_BASE_URL!;
  const { pages, problems } = await crawl({ site, media, knownHosts: external ? [] : SEEDED_HOSTS });
  console.log(`site check: ${pages} addresses of ${site}`);
  // The made-up settings hold two placeholders on purpose and the made-up answers one, so the check must find those here.
  const seeded = !external ? ["[عنوان المسجد]", "[نشأة الشيخ وطلبه للعلم وشيوخه ومؤلفاته، بالنص اللي يكتبه الشيخ]", SEEDED_ANSWER] : [];
  expect(problems.filter(({ rule, found }) => !(rule === "placeholder" && seeded.includes(found)))).toEqual([]);
  expect(problems.map(({ found }) => found).sort()).toEqual(seeded.sort());
  expect(pages, "a crawl that finds almost nothing proves nothing").toBeGreaterThan(external ? 8 : 100);
});
