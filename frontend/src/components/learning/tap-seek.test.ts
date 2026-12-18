import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { ar } from "../../lib/i18n/dictionaries/ar";
import { en } from "../../lib/i18n/dictionaries/en";
import { createTouchTapGesture, resetTouchTapGesture, tapSeekDirection, touchTap } from "./player-controls-behavior";
import { TAP_SEEK_STEP_SECONDS, TAP_SEEK_WINDOW_MS } from "./player-controls-model";

function frontendRoot(): string {
  return process.cwd().endsWith("/frontend") ? process.cwd() : join(process.cwd(), "frontend");
}

function shipped(relativePath: string): string {
  return readFileSync(join(frontendRoot(), relativePath), "utf8");
}

/** A media element whose `play()` settles later, like a real one, with a seekable timeline. */
function tapMedia(playing: boolean, currentTime = 60, duration = 600) {
  const media = {
    paused: !playing,
    ended: false,
    currentTime,
    duration,
    playRequests: 0,
    pauseCalls: 0,
    play() {
      media.playRequests += 1;
      return new Promise<void>(() => {});
    },
    pause() {
      media.pauseCalls += 1;
      media.paused = true;
    },
  };
  return media;
}

test("a single tap plays or pauses at once, like a click", () => {
  const running = tapMedia(true);
  assert.deepEqual(touchTap(createTouchTapGesture(), running, 1000, 1, () => {}), { kind: "toggle", result: "pause" });
  assert.equal(running.paused, true);

  const paused = tapMedia(false);
  assert.deepEqual(touchTap(createTouchTapGesture(), paused, 1000, -1, () => {}), { kind: "toggle", result: "play" });
  assert.equal(paused.playRequests, 1);
  assert.equal(paused.currentTime, 60, "a single tap never seeks");
});

test("a double-tap on the right moves forward one step and leaves a running Lesson running", () => {
  const media = tapMedia(true);
  const gesture = createTouchTapGesture();
  touchTap(gesture, media, 1000, 1, () => {});
  assert.equal(media.paused, true, "the first tap paused, as a single tap must");

  const outcome = touchTap(gesture, media, 1200, 1, () => {});
  assert.deepEqual(outcome, { kind: "seek", direction: 1, seconds: TAP_SEEK_STEP_SECONDS });
  assert.equal(media.currentTime, 60 + TAP_SEEK_STEP_SECONDS);
  assert.equal(media.playRequests, 1, "playback is restored to running");
});

test("a double-tap on the left moves back one step and leaves a paused Lesson paused", () => {
  const media = tapMedia(false);
  const gesture = createTouchTapGesture();
  touchTap(gesture, media, 1000, -1, () => {});
  touchTap(gesture, media, 1150, -1, () => {});
  assert.equal(media.currentTime, 60 - TAP_SEEK_STEP_SECONDS);
  assert.equal(media.paused, true);
  assert.equal(media.pauseCalls, 1, "the play the first tap requested is undone");
});

test("every further tap in the burst adds a step, without toggling playback again", () => {
  const media = tapMedia(true);
  const gesture = createTouchTapGesture();
  touchTap(gesture, media, 1000, 1, () => {});
  touchTap(gesture, media, 1200, 1, () => {});
  touchTap(gesture, media, 1400, 1, () => {});
  const fourth = touchTap(gesture, media, 1600, 1, () => {});
  assert.deepEqual(fourth, { kind: "seek", direction: 1, seconds: 3 * TAP_SEEK_STEP_SECONDS });
  assert.equal(media.currentTime, 60 + 3 * TAP_SEEK_STEP_SECONDS);
  assert.equal(media.playRequests, 1);
  assert.equal(media.pauseCalls, 1);
});

test("a tap after the window starts a new gesture", () => {
  const media = tapMedia(true);
  const gesture = createTouchTapGesture();
  touchTap(gesture, media, 1000, 1, () => {});
  const late = touchTap(gesture, media, 1000 + TAP_SEEK_WINDOW_MS + 1, 1, () => {});
  assert.equal(late.kind, "toggle");
  assert.equal(media.currentTime, 60);
});

test("turning to the other side inside a burst restarts that side's count", () => {
  const media = tapMedia(true);
  const gesture = createTouchTapGesture();
  touchTap(gesture, media, 1000, 1, () => {});
  touchTap(gesture, media, 1200, 1, () => {});
  const back = touchTap(gesture, media, 1400, -1, () => {});
  assert.deepEqual(back, { kind: "seek", direction: -1, seconds: TAP_SEEK_STEP_SECONDS });
  assert.equal(media.currentTime, 60);
});

test("seeking stays inside the Lesson", () => {
  const start = tapMedia(true, 2);
  const gesture = createTouchTapGesture();
  touchTap(gesture, start, 1000, -1, () => {});
  touchTap(gesture, start, 1100, -1, () => {});
  assert.equal(start.currentTime, 0);

  const end = tapMedia(true, 598);
  const endGesture = createTouchTapGesture();
  touchTap(endGesture, end, 1000, 1, () => {});
  touchTap(endGesture, end, 1100, 1, () => {});
  assert.equal(end.currentTime, 600);
});

test("a reset ends the burst", () => {
  const media = tapMedia(true);
  const gesture = createTouchTapGesture();
  touchTap(gesture, media, 1000, 1, () => {});
  resetTouchTapGesture(gesture);
  assert.equal(touchTap(gesture, media, 1100, 1, () => {}).kind, "toggle");
});

test("the left half goes back and the right half goes forward", () => {
  assert.equal(tapSeekDirection(10, 800), -1);
  assert.equal(tapSeekDirection(399, 800), -1);
  assert.equal(tapSeekDirection(400, 800), 1);
  assert.equal(tapSeekDirection(790, 800), 1);
  assert.equal(tapSeekDirection(0, 0), 1, "an unmeasured surface never throws");
});

test("the Lesson Player wires the tap gesture to touch only and keeps mouse double-click fullscreen", () => {
  const player = shipped("src/components/learning/lesson-player.tsx");
  assert.match(player, /onPointerDown=\{surfacePointerDown\}/);
  assert.match(player, /if \(surfacePointerRef\.current === "touch"\) \{/);
  assert.match(player, /touchTap\(touchTapRef\.current, video, event\.timeStamp, direction/);
  // WebKit synthesises a `dblclick` from two taps; it must not also go fullscreen.
  assert.match(player, /const surfaceDoubleClicked = useCallback\(\(\) => \{\s*if \(surfacePointerRef\.current === "touch"\) return;/);
  assert.match(player, /toggleFullscreen\(\);/);
  // Double-tap-to-zoom would swallow the second tap.
  assert.match(player, /"relative w-full touch-manipulation"/);
  assert.match(player, /resetTouchTapGesture\(touchTapGesture\)/);
});

test("the tap-seek badge is labelled in both languages", () => {
  for (const labels of [en.player, ar.player]) {
    assert.match(labels.tapSeekSecondsFew, /\{seconds\}/);
    assert.match(labels.tapSeekSecondsMany, /\{seconds\}/);
  }
  assert.equal(ar.player.tapSeekSecondsFew.replace("{seconds}", "5"), "5 ثوانٍ");
  assert.equal(ar.player.tapSeekSecondsMany.replace("{seconds}", "15"), "15 ثانية");
});
