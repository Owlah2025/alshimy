import fs from "node:fs";
import path from "node:path";
import { API_BINARY_PATH, apiLogPath, RUN_STATE_FILE_PATH, type RunState } from "../../src/lib/api/e2e-infrastructure";
import { CHANNEL, MAIN_PLAYLIST, playlistLink, youTube, YOUTUBE_KEY } from "../youtube";
import { signedInAdmin } from "./admin-api";
import { PUBLIC_PAGES } from "./pages";
import { expect, test } from "./test";

/**
 * Spec 004 — the public site does not need YouTube (FR-034, SC-007), no page of it asks another host before the
 * visitor presses play (SC-008), and the key stays on the server (FR-037, SC-009).
 */
test.describe.configure({ mode: "serial" });

let admin: Awaited<ReturnType<typeof signedInAdmin>>;
let link: string | null = null;

test.beforeAll(async () => {
  await youTube({ do: "reset" });
  admin = await signedInAdmin();
  link = await admin.setYouTube(CHANNEL);
  // The site knew the channel when YouTube stopped answering.
  await expect.poll(async () => (await detection()).channel, { timeout: 40_000 }).not.toBeNull();
  await youTube({ do: "fail", as: "500" });
});

test.afterAll(async () => {
  await youTube({ do: "reset" });
  await admin.setYouTube(link);
  await admin.close();
});

const detection = async () => (await admin.send("GET", "/live")).detection;

/** Waits until the run's worker has met the failure. */
const met = (problem: string) => expect.poll(async () => (await detection()).problem, { timeout: 40_000 }).toBe(problem);

test("without an answer of YouTube every public page is as before, and none asks another host", async ({ page }) => {
  test.setTimeout(90_000);
  await met("unavailable");
  const foreign: string[] = [];
  page.on("request", (request) => {
    const { protocol, hostname } = new URL(request.url());
    if (protocol.startsWith("http") && !/^(localhost|127\.0\.0\.1)$/.test(hostname)) foreign.push(`${page.url()}: ${request.url()}`);
  });
  for (const { path: address, title } of PUBLIC_PAGES) {
    const response = await page.goto(address, { waitUntil: "networkidle" });
    expect(response?.status(), address).toBe(200);
    await expect(page.getByRole("heading", { level: 1 }), address).toHaveText(title);
  }
  expect(foreign).toEqual([]);
});

test("the key is in no answer, no log and no file of the site", async ({ request }) => {
  test.setTimeout(90_000);
  const said: Record<string, string> = {};
  const preview = async (failure: string) => {
    said[`a preview, ${failure}`] = await admin.send("POST", "/youtube/playlist-previews", { url: playlistLink(MAIN_PLAYLIST) }).then(
      () => expect(failure, "the preview was refused").toBe(""),
      (error: Error) => error.message,
    ) as string;
  };
  await preview("500");
  // Last: it ends the day of the run's budget.
  await youTube({ do: "fail", as: "quota" });
  await met("quota");
  await preview("quota");
  for (const address of ["/live", "/site-settings"]) said[`/admin${address}`] = JSON.stringify(await admin.send("GET", address));
  for (const address of ["/api/v1/home", "/api/v1/live", "/api/v1/site-settings"]) said[address] = await (await request.get(address)).text();

  const { runId } = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf-8")) as RunState;
  said["the log of the API"] = fs.readFileSync(apiLogPath(runId), "utf-8");
  said["the log of the worker"] = fs.readFileSync(`${API_BINARY_PATH}-worker-${runId}.log`, "utf-8");
  expect(said["the log of the worker"], "the worker wrote down that YouTube did not answer").toContain("youtube");

  const build = path.join(__dirname, "..", "..", ".next");
  for (const file of fs.readdirSync(build, { recursive: true, encoding: "utf-8" })) {
    const full = path.join(build, file);
    if (!file.startsWith("cache") && fs.statSync(full).isFile()) said[file] = fs.readFileSync(full, "latin1");
  }
  // Not `toContain`: a failure would print the whole file.
  for (const [where, text] of Object.entries(said)) expect(text.includes(YOUTUBE_KEY), where).toBe(false);
});
