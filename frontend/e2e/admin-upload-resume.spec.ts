import fs from "fs";
import path from "path";
import { expect, test } from "./test";
import { addLesson, createSeries, fixture, lessonPanel } from "./admin-content";
import { expectNoPartTwice, heldWhenChosenAgain, partOf } from "./parts";
import { ADMIN } from "./session/principals";
import { signInWithSeededSession } from "./session/sign-in";
import { PARALLEL_PARTS } from "../src/lib/upload/upload";

/**
 * SC-002 — a long recording survives a lost connection and a closed tab (quickstart §3). The file is
 * the silent minute repeated, sent to real storage. `ALSHIMY_E2E_AUDIO_MB` makes it longer. Twelve parts: whatever was in the
 * air at a cut can have arrived too, and some must still be left for the second tab.
 */
const AUDIO_MB = Number(process.env.ALSHIMY_E2E_AUDIO_MB ?? 96);

test("an upload goes on from its last finished part, and no part is sent twice", async ({ context }, testInfo) => {
  test.setTimeout(150_000);
  const minute = fs.readFileSync(fixture("silent-60s.mp3"));
  const long = testInfo.outputPath("long.mp3");
  fs.mkdirSync(path.dirname(long), { recursive: true });
  fs.writeFileSync(long, Buffer.concat(Array(Math.ceil((AUDIO_MB * 1024 * 1024) / minute.length)).fill(minute)));

  const page = await signInWithSeededSession(context, ADMIN);
  await createSeries(page, "سلسلة استكمال الرفع");
  await addLesson(page, "درس طويل");
  const lessonURL = page.url();

  // A home connection's pace, so that the cut lands in the middle of the file.
  const network = await context.newCDPSession(page);
  await network.send("Network.enable");
  const connection = (offline: boolean) =>
    network.send("Network.emulateNetworkConditions", {
      offline,
      latency: 20,
      downloadThroughput: -1,
      uploadThroughput: (AUDIO_MB / 12) * 1024 * 1024,
    });
  await connection(false);

  // Every part that a page heard storage answer for, by number.
  const arrived: string[] = [];
  let whenArrived: () => void = () => undefined;
  context.on("response", (response) => {
    const part = partOf(response.url());
    if (part && response.request().method() === "PUT" && response.ok()) {
      arrived.push(part);
      whenArrived();
    }
  });
  const parts = (count: number) =>
    new Promise<void>((resolve) => {
      whenArrived = () => {
        if (arrived.length >= count) resolve();
      };
      whenArrived();
    });

  const field = lessonPanel(page).getByTestId("lesson-audio");
  const status = field.getByTestId("upload-status");
  const partCount = Math.ceil(fs.statSync(long).size / (8 * 1024 * 1024));

  await test.step("the connection drops, then comes back", async () => {
    await field.locator('input[type="file"]').setInputFiles(long);
    await parts(1);
    await connection(true);
    await page.waitForTimeout(2_000);
    expect(arrived.length).toBeLessThan(partCount);
    await expect(status).toHaveAttribute("data-phase", "uploading");
    await connection(false);
    await parts(Math.min(arrived.length + 1, partCount - 1));
  });

  // Nobody hears that this part arrived. Only storage knows.
  let unheard = "";
  await test.step("one more part arrives, and its answer is lost", async () => {
    await connection(true);
    await page.waitForTimeout(500);
    expect(arrived.length + PARALLEL_PARTS).toBeLessThan(partCount);
    let stored = false;
    await page.route(
      (url) => partOf(url.href) !== null,
      async (route) => {
        if (!unheard) {
          unheard = partOf(route.request().url())!;
          stored = (await route.fetch()).ok();
        }
        await route.abort("internetdisconnected");
      },
    );
    await connection(false);
    await expect.poll(() => stored).toBe(true);
  });

  const first = [...arrived.splice(0), unheard];
  const held = await test.step("the tab is closed, and the same file is chosen again", async () => {
    await page.close();
    const again = await context.newPage();
    await again.goto(lessonURL);
    const audio = lessonPanel(again).getByTestId("lesson-audio");
    const stored = await heldWhenChosenAgain(again, () => audio.locator('input[type="file"]').setInputFiles(long));
    await expect(audio.getByTestId("upload-status")).toHaveAttribute("data-phase", "ready", { timeout: 90_000 });
    return stored;
  });

  expectNoPartTwice(partCount, { first, held, second: arrived });
});
