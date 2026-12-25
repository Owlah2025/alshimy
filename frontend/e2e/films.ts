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
 * One picture that stands still for so many seconds, already cut into pieces, so that a photograph of the page is the same
 * at any moment. It has one level only: with two, the measured speed would decide which one is seen. Drawn once for a
 * run. Gives the folder.
 *
 * Ten pictures a second, as the worker makes them at least. With one, ffmpeg put the sound of 1:15 into another piece in three
 * films of ten, and the page waited for it for ever.
 */
export function stillFilm(seconds: number): string {
  const folder = path.join(path.dirname(RUN_STATE_FILE_PATH), `still-film-${seconds}`);
  const master = path.join(folder, "master.m3u8");
  if (fs.existsSync(master)) return folder;
  fs.mkdirSync(folder, { recursive: true });
  execFileSync("ffmpeg", [
    "-hide_banner", "-loglevel", "error", "-y",
    "-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=10,trim=end_frame=1,loop=loop=-1:size=1,setpts=N/(10*TB)",
    "-f", "lavfi", "-i", "anullsrc=channel_layout=mono:sample_rate=48000",
    "-t", String(seconds), "-r", "10", "-g", "20", "-bf", "0",
    "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac",
    "-f", "hls", "-hls_time", "6", "-hls_playlist_type", "vod", "-hls_segment_filename", path.join(folder, "s%05d.ts"),
    path.join(folder, "720p.m3u8"),
  ]);
  fs.writeFileSync(master, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=900000,RESOLUTION=1280x720\n720p.m3u8\n");
  return folder;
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
