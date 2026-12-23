import { expect, test } from "./test";

/**
 * The public data set itself (spec 003, research R15): the settings an admin would have typed, and
 * files that really play, with the length their rows say.
 */
test("the seeded settings and files are the ones the other specs rely on", async ({ page }) => {
  await page.goto("/");
  const settings = await page.request.get("/api/v1/site-settings");
  expect((await settings.json()).mosque_name).toBe("مسجد الدفراوي");

  const storage = process.env.PUBLIC_MEDIA_BASE_URL;
  const thirdLesson = `${storage}/media/f11e000a-0000-0000-0000-000000000004/f11e000f-0000-0000-0000-000000000004.mp3`;
  const duration = await page.evaluate(
    (src) =>
      new Promise<number>((resolve, reject) => {
        const audio = new Audio(src);
        audio.onloadedmetadata = () => resolve(audio.duration);
        audio.onerror = () => reject(new Error(audio.error?.message || "the file does not play"));
      }),
    thirdLesson,
  );
  expect(Math.round(duration)).toBe(42 * 60 + 15);
});
