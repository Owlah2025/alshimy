import type { Page, Request } from "@playwright/test";
import { signedInAdmin } from "./admin-api";
import { lessonID, NAWAWI } from "./pages";
import { expect, test } from "./test";

/** US9 of spec 006 — a lesson that begins is counted, and nobody learns who played it (FR-042, BR-D3). */
test.use({ viewport: { width: 390, height: 844 } });

const lesson = (number: number) => ({ path: `/series/${NAWAWI.slug}/${number}`, id: lessonID(2, number) });

function countsOf(page: Page): Request[] {
  const asked: Request[] = [];
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/v1/plays") asked.push(request);
  });
  return asked;
}

test("a lesson counts once while the page is open, a sound and a video of YouTube, without a cookie", async ({ page, context }) => {
  // Also with a cookie of the site on the device.
  await context.addCookies([{ name: "alshimy_test_mark", value: "1", url: "http://127.0.0.1" }]);
  await page.route(/youtube/, (route) => route.fulfill({ contentType: "text/html", body: "<title>player</title>" }));
  const admin = await signedInAdmin();
  const plays = async () => ((await admin.send("GET", "/dashboard")) as { week: { plays: number } }).week.plays;
  const before = await plays();
  const counts = countsOf(page);

  const heard = lesson(5);
  await page.goto(heard.path);
  await expect(page.getByRole("button", { name: "تشغيل", exact: true })).toBeVisible();
  expect(counts).toHaveLength(0);
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect.poll(() => counts.length).toBe(1);
  await page.getByRole("button", { name: "إيقاف مؤقت" }).click();
  await page.getByRole("button", { name: "تشغيل", exact: true }).click();
  await expect(page.getByRole("button", { name: "إيقاف مؤقت" })).toBeVisible();

  // On to another lesson without a new load of the page.
  const watched = lesson(3);
  await page.getByRole("link", { name: "رجوع للسلسلة" }).click();
  await page.locator(`a[href$="/3"]`).first().click();
  await page.getByRole("button", { name: "شغّل الفيديو" }).click();
  await expect(page.locator("iframe")).toHaveCount(1);
  await expect.poll(() => counts.length).toBe(2);

  expect(counts.map((request) => request.postData())).toEqual([heard, watched].map(({ id }) => JSON.stringify({ item_id: id })));
  for (const request of counts) {
    expect((await request.allHeaders()).cookie).toBeUndefined();
    const answer = await request.response();
    expect(answer!.status()).toBe(204);
    expect(await answer!.headerValue("set-cookie")).toBeNull();
  }
  expect(await plays()).toBe(before + 2);
  await admin.close();
});
