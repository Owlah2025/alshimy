import assert from "node:assert/strict";
import { test } from "node:test";
import { listenToLockScreen, showLesson, showPlace } from "./media-session";

type Handler = MediaSessionActionHandler | null;

/** A lock screen that knows everything but the parts in `unknown`. */
function lockScreen(...unknown: string[]) {
  const handlers = new Map<string, Handler>();
  const positions: (MediaPositionState | undefined)[] = [];
  const session = {
    metadata: null as MediaMetadata | null,
    playbackState: "none" as MediaSessionPlaybackState,
    setActionHandler(action: string, handler: Handler) {
      if (unknown.includes(action)) throw new TypeError(`${action} is not known`);
      handlers.set(action, handler);
    },
    setPositionState(state?: MediaPositionState) {
      if (unknown.includes("position")) throw new TypeError("no position");
      positions.push(state);
    },
  };
  return { session, handlers, positions };
}

function pressed() {
  const presses: string[] = [];
  return {
    presses,
    controls: {
      play: () => void presses.push("play"),
      pause: () => void presses.push("pause"),
      skip: (direction: 1 | -1) => void presses.push(`skip ${direction}`),
      seek: (position: number) => void presses.push(`seek ${position}`),
    },
  };
}

const describe = (words: MediaMetadataInit) => words as MediaMetadata;

test("each press on the lock screen reaches the player", () => {
  const { session, handlers } = lockScreen();
  const { presses, controls } = pressed();
  listenToLockScreen(session, controls);
  for (const action of ["play", "pause", "seekbackward", "seekforward"] as const) handlers.get(action)?.({ action });
  handlers.get("seekto")?.({ action: "seekto", seekTime: 760 });
  handlers.get("seekto")?.({ action: "seekto" });
  assert.deepEqual(presses, ["play", "pause", "skip -1", "skip 1", "seek 760"]);
});

test("a press that the browser does not know leaves the others", () => {
  for (const missing of ["play", "pause", "seekbackward", "seekforward", "seekto"]) {
    const { session, handlers } = lockScreen(missing);
    listenToLockScreen(session, pressed().controls);
    assert.equal(handlers.size, 4, missing);
    assert.equal(handlers.has(missing), false);
  }
});

test("the presses are taken back", () => {
  const { session, handlers } = lockScreen("seekto");
  listenToLockScreen(session, pressed().controls)();
  assert.deepEqual([...handlers.values()], [null, null, null, null]);
});

test("the lock screen says the lesson, its series and the sheikh, and nothing without a lesson", () => {
  const { session } = lockScreen();
  showLesson(session, { title: "الدرس", series: "السلسلة", sheikh: "الشيخ" }, describe);
  assert.deepEqual(session.metadata, { title: "الدرس", album: "السلسلة", artist: "الشيخ" });
  showLesson(session, null, describe);
  assert.equal(session.metadata, null);
});

test("the place is inside the lesson, and unknown while its length is", () => {
  const { session, positions } = lockScreen();
  showPlace(session, { running: true, position: 100.4, duration: 100, speed: 1.5 });
  assert.equal(session.playbackState, "playing");
  assert.deepEqual(positions.pop(), { duration: 100, position: 100, playbackRate: 1.5 });
  showPlace(session, { running: false, position: 5, duration: null, speed: 1 });
  assert.equal(session.playbackState, "paused");
  assert.equal(positions.pop(), undefined);
  showPlace(session, null);
  assert.equal(session.playbackState, "none");
});

test("a browser without a lock screen, or without its position, is no error", () => {
  const { controls } = pressed();
  assert.doesNotThrow(() => listenToLockScreen(undefined, controls)());
  assert.doesNotThrow(() => showLesson(undefined, null));
  assert.doesNotThrow(() => showPlace(undefined, null));
  const { session } = lockScreen("position");
  showPlace(session, { running: true, position: 5, duration: 100, speed: 1 });
  assert.equal(session.playbackState, "playing");
  // `MediaMetadata` itself is missing here, as in an old browser.
  assert.doesNotThrow(() => showLesson(session, { title: "الدرس", series: "السلسلة", sheikh: "الشيخ" }));
});
