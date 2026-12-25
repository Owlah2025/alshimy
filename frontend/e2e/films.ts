import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { RUN_STATE_FILE_PATH } from "../src/lib/api/e2e-infrastructure";

type Film = {
  seconds?: number;
  /** Any size that ffmpeg takes, such as `1280x720`, or `720x1280` for an upright one. */
  size?: string;
  sound?: boolean;
  /** The file is made this long with an empty box at its end, as cameras leave them. */
  megabytes?: number;
};

/**
 * Holds the run's own worker while something is looked at that it would change within seconds. Nothing it holds in
 * the database runs out in that time.
 */
export async function whileTheWorkerStands(look: () => Promise<void>): Promise<void> {
  const { workerPid } = JSON.parse(fs.readFileSync(RUN_STATE_FILE_PATH, "utf8")) as { workerPid?: number | null };
  if (!workerPid) throw new Error("this run has no worker of its own");
  process.kill(workerPid, "SIGSTOP");
  try {
    await look();
  } finally {
    process.kill(workerPid, "SIGCONT");
  }
}

/**
 * Draws a film with ffmpeg: moving figures and a tone. No suite uses a recording of anybody, or a film
 * from the internet (spec 005, `BR-C8`).
 */
export function makeFilm(file: string, { seconds = 2, size = "640x360", sound = true, megabytes }: Film = {}): string {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  execFileSync("ffmpeg", [
    "-hide_banner", "-loglevel", "error", "-y",
    "-f", "lavfi", "-i", `testsrc2=size=${size}:rate=25`,
    ...(sound ? ["-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000"] : []),
    "-t", String(seconds),
    "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
    ...(sound ? ["-c:a", "aac", "-ac", "1"] : []),
    file,
  ]);
  if (megabytes) {
    const missing = megabytes * 1024 * 1024 - fs.statSync(file).size;
    const box = Buffer.alloc(missing);
    box.writeUInt32BE(missing, 0);
    box.write("free", 4, "latin1");
    fs.appendFileSync(file, box);
  }
  return file;
}
