import { readPublic } from "@/lib/live/poll";
import type { LiveStream } from "./public-types";

/** The live stream now, null for none, undefined when nobody answered. */
export async function readLive(): Promise<LiveStream | null | undefined> {
  return (await readPublic<{ live: LiveStream | null }>("/live"))?.live;
}
