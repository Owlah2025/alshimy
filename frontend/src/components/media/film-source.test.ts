import assert from "node:assert/strict";
import { test } from "node:test";
import type Hls from "hls.js";
import { openNatively, openWithHLS } from "./film-source";

const level = (lines: number) => ({ lines, url: `https://media.example/film/${lines}p/playlist.m3u8` });
const film = { url: "https://media.example/film/master.m3u8", levels: [level(720), level(480)] };

/** As much of a `<video>` as a film needs, and what was asked of it. */
function screen() {
  const listeners = new Map<string, () => void>();
  const asked: string[] = [];
  const video = {
    paused: true,
    currentTime: 0,
    set src(address: string) {
      asked.push(address);
      video.currentTime = 0;
    },
    removeAttribute: (name: string) => void asked.push(`no ${name}`),
    load: () => void asked.push("load"),
    play: async () => void asked.push("play"),
    addEventListener: (name: string, listener: () => void) => void listeners.set(name, listener),
    removeEventListener: (name: string) => void listeners.delete(name),
  };
  return { video: video as unknown as HTMLVideoElement & { paused: boolean }, asked, tell: (name: string) => listeners.get(name)?.(), listeners };
}

/** hls.js, without its work: what it was told, and a way to let it speak. */
function library({ supported = true } = {}) {
  const made: FakeHls[] = [];
  class FakeHls {
    static isSupported = () => supported;
    static Events = { MANIFEST_PARSED: "manifest", ERROR: "error" };
    levels: { uri: string }[] = [];
    nextLevel: number | null = null;
    source = "";
    media: unknown = null;
    destroyed = false;
    private handlers = new Map<string, (event: string, data: unknown) => void>();
    constructor(readonly config: { startPosition: number; capLevelToPlayerSize: boolean }) {
      made.push(this);
    }
    on(event: string, handler: (event: string, data: unknown) => void) {
      this.handlers.set(event, handler);
    }
    loadSource(url: string) {
      this.source = url;
    }
    attachMedia(video: { paused: boolean }) {
      this.media = video;
      // A new source stops an element that was told to play a moment ago, without an event.
      video.paused = true;
    }
    destroy() {
      this.destroyed = true;
    }
    tell(event: string, data: unknown = {}) {
      this.handlers.get(event)?.(event, data);
    }
  }
  return { made, load: async () => FakeHls as unknown as typeof Hls };
}

const settled = () => new Promise((resolve) => setImmediate(resolve));

test("Apple's player gets the film at once, and goes to the place as soon as it can", () => {
  const { video, asked, tell } = screen();
  let place = 750;
  openNatively(video, film, { quality: "auto", position: () => place, onFailed() {} });
  assert.deepEqual(asked, [film.url]);
  // The visitor moved the bar before the film was there.
  place = 900;
  tell("loadedmetadata");
  assert.equal(video.currentTime, 900);
});

test("on an Apple device a level is a list of its own: the place stays, and a film that played plays on", () => {
  const { video, asked, tell } = screen();
  const open = openNatively(video, film, { quality: 480, position: () => 120, onFailed() {} });
  open.choose(720);
  tell("loadedmetadata");
  assert.deepEqual(asked, [level(480).url, level(720).url]);
  assert.equal(video.currentTime, 120);
  video.paused = false;
  open.choose("auto");
  open.choose("auto");
  assert.deepEqual(asked.slice(2), [film.url, "play"]);
});

test("a closed film leaves nothing behind on an Apple device", () => {
  const { video, asked, listeners } = screen();
  openNatively(video, film, { quality: "auto", position: () => 0, onFailed() {} }).close();
  assert.deepEqual(asked.slice(1), ["no src", "load"]);
  assert.equal(listeners.size, 0);
});

test("hls.js starts at the place, takes no more lines than the picture has, and follows the remembered choice", async () => {
  const { video, asked } = screen();
  const { made, load } = library();
  const open = openWithHLS(video, film, { quality: 480, position: () => 750, onFailed: () => assert.fail() }, load);
  assert.equal(made.length, 0, "nothing is made before the library is there");
  await settled();
  const [hls] = made;
  assert.deepEqual(hls.config, { startPosition: 750, capLevelToPlayerSize: true });
  assert.deepEqual([hls.source, hls.media], [film.url, video]);
  assert.equal(hls.nextLevel, null);
  hls.levels = [{ uri: level(480).url }, { uri: level(720).url }];
  hls.tell("manifest");
  assert.equal(hls.nextLevel, 0);
  open.choose(720);
  assert.equal(hls.nextLevel, 1);
  open.choose("auto");
  assert.equal(hls.nextLevel, -1);
  assert.deepEqual(asked, [], "a new choice asks for no new film");
});

test("a film that was told to play before hls.js was there plays, and one that was stopped meanwhile does not", async () => {
  for (const paused of [false, true]) {
    const { video, asked } = screen();
    const { load } = library();
    openWithHLS(video, film, { quality: "auto", position: () => 0, onFailed() {} }, load);
    video.paused = paused;
    await settled();
    assert.deepEqual(asked, paused ? [] : ["play"]);
  }
});

test("a choice made while hls.js is on its way counts", async () => {
  const { made, load } = library();
  const open = openWithHLS(screen().video, film, { quality: "auto", position: () => 0, onFailed() {} }, load);
  open.choose(480);
  await settled();
  made[0].levels = [{ uri: level(480).url }, { uri: level(720).url }];
  made[0].tell("manifest");
  assert.equal(made[0].nextLevel, 0);
});

test("only a fatal error is a failure, and it is told once", async () => {
  const { video, asked } = screen();
  const { made, load } = library();
  let failures = 0;
  openWithHLS(video, film, { quality: "auto", position: () => 0, onFailed: () => (failures += 1) }, load);
  await settled();
  made[0].tell("error", { fatal: false });
  assert.deepEqual([failures, made[0].destroyed], [0, false]);
  made[0].tell("error", { fatal: true });
  made[0].tell("error", { fatal: true });
  assert.deepEqual([failures, made[0].destroyed, asked], [1, true, ["no src", "load"]]);
});

test("a library that does not come, or does not work here, is a failure", async () => {
  for (const load of [() => Promise.reject(new Error("offline")), library({ supported: false }).load]) {
    let failures = 0;
    openWithHLS(screen().video, film, { quality: "auto", position: () => 0, onFailed: () => (failures += 1) }, load);
    await settled();
    assert.equal(failures, 1);
  }
});

test("a film that is closed before hls.js came is never opened", async () => {
  const { made, load } = library();
  let failures = 0;
  const open = openWithHLS(screen().video, film, { quality: "auto", position: () => 0, onFailed: () => (failures += 1) }, load);
  open.close();
  await settled();
  assert.deepEqual([made.length, failures], [0, 0]);
});
