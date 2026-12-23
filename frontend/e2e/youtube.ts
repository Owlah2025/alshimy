import { expect } from "@playwright/test";
import { youTubeOrigin } from "../src/lib/api/e2e-ports";

/** The run's YouTube in memory (`backend/internal/youtube/youtubetest`). Everything in it is invented. */
export const CHANNEL = "https://www.youtube.com/channel/UCtestchannel00000000001";
export const MAIN_PLAYLIST = "PLtestmain0001";
export const NEWEST_FIRST_PLAYLIST = "PLtestnewest01";
export const OTHER_PLAYLIST = "PLtestother001";

/** The key the run's API and worker send to it. `without-youtube.spec.ts` looks for it where no key may be. */
export const YOUTUBE_KEY = "e2e-youtube-key-canary";

export const playlistLink = (id: string) => `https://www.youtube.com/playlist?list=${id}`;

/** Changes what YouTube has or how it answers (`contracts/youtube.md`, "The fake"). */
export async function youTube(command: { do: string } & Record<string, unknown>): Promise<void> {
  const answer = await fetch(`${youTubeOrigin()}/_control`, { method: "POST", body: JSON.stringify(command) });
  expect(answer.status, `${command.do}: ${answer.ok ? "" : await answer.text()}`).toBe(204);
}
