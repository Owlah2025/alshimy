import assert from "node:assert/strict";
import { beforeEach, mock, test } from "node:test";
import { wholeFile } from "./whole-file";

/** As much of an `<audio>` as a source needs. `refuses`: this browser wants another press. */
class Sound {
  src: string | null = null;
  currentTime = 0;
  paused = true;
  plays = 0;
  refuses = false;
  async play() {
    this.plays += 1;
    if (this.refuses) throw new DOMException("", "NotAllowedError");
    this.paused = false;
  }
  pause() {
    this.paused = true;
  }
  load() {
    this.paused = true;
  }
  removeAttribute() {
    this.src = null;
  }
}

const file = new Blob(["sound"]);
const at = (seconds: number) => () => seconds;
const never = () => assert.fail("it did not fail");
/** The addresses in memory that are not let go yet. */
const kept = new Set<string>();

beforeEach(() => {
  mock.restoreAll();
  kept.clear();
  let number = 0;
  mock.method(URL, "createObjectURL", () => {
    const address = `blob:${(number += 1)}`;
    kept.add(address);
    return address;
  });
  mock.method(URL, "revokeObjectURL", (address: string) => kept.delete(address));
});

const make = (fetchFile: (signal: AbortSignal) => Promise<Blob>) => {
  const sound = new Sound();
  return { sound, element: sound as unknown as HTMLAudioElement, source: wholeFile(fetchFile) };
};

test("a press before the file is here plays it when it comes, from the place that is wanted then", async () => {
  const { sound, element, source } = make(async () => file);
  const opened = source.open(element, null, at(30), never);
  await sound.play();
  await opened;
  assert.deepEqual([sound.src, sound.currentTime, sound.paused], ["blob:1", 30, false]);
});

test("without a press, or after a pause, the file waits", async () => {
  const { sound, element, source } = make(async () => file);
  const opened = source.open(element, null, at(0), never);
  await sound.play();
  sound.pause();
  await opened;
  assert.deepEqual([sound.src, sound.paused, sound.plays], ["blob:1", true, 1]);
});

test("a browser that wants another press gets a pause, not a failure", async () => {
  const { sound, element, source } = make(async () => file);
  const opened = source.open(element, null, at(0), never);
  sound.paused = false;
  sound.refuses = true;
  await opened;
  assert.equal(sound.paused, true);
});

test("a file that does not come is a failure, and the next try fetches it again", async () => {
  let tries = 0;
  let failures = 0;
  const { sound, element, source } = make(async () => {
    tries += 1;
    if (tries === 1) throw new Error("offline");
    return file;
  });
  sound.paused = false;
  await source.open(element, null, at(0), () => (failures += 1));
  assert.deepEqual([failures, sound.src, sound.paused], [1, null, true]);

  const again = source.again(element, null, at(12), never);
  await sound.play();
  await again;
  assert.deepEqual([sound.src, sound.currentTime, sound.paused], ["blob:1", 12, false]);
});

test("closing stops the way of the file and lets go of the memory", async () => {
  let stopped = false;
  const { sound, element, source } = make(async (signal) => {
    signal.addEventListener("abort", () => (stopped = true));
    return file;
  });
  const opened = source.open(element, null, at(0), never);
  source.close(element);
  await opened;
  assert.deepEqual([stopped, sound.src, kept.size], [true, null, 0]);

  await source.open(element, null, at(0), never);
  assert.equal(kept.size, 1);
  source.close(element);
  assert.deepEqual([sound.src, kept.size], [null, 0]);
});
