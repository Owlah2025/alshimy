import { readPublic } from "@/lib/live/poll";
import type { LiveStream } from "./public-types";

/** The live stream now, null for none, and the server's clock; undefined when nobody answered. */
export async function readLive(): Promise<{ stream: LiveStream | null; serverMS: number } | undefined> {
  const answer = await readPublic<{ live: LiveStream | null }>("/live");
  return answer && { stream: answer.body.live, serverMS: answer.serverMS };
}
