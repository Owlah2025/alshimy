import assert from "node:assert/strict";
import { test } from "node:test";
import { clampPosition, hasMoved, initialPlayer, isRunning, nextSpeed, reducePlayer, SPEEDS, type PlayerEvent, type PlayerState, type Speed } from "./machine";

const third = { id: "3", url: "https://media.test/3.mp3", duration: 100 };
const fourth = { id: "4", url: "https://media.test/4.mp3", duration: 200 };

function after(...events: PlayerEvent[]): PlayerState {
  return events.reduce<PlayerState>(reducePlayer, initialPlayer);
}

test("a lesson is loaded paused, at its start or at a remembered place", () => {
  assert.deepEqual(after({ type: "load", track: third }), {
    track: third,
    status: "paused",
    position: 0,
    duration: 100,
    speed: 1,
    resumeFrom: null,
  });
  assert.equal(after({ type: "load", track: third, position: 40 }).position, 40);
  assert.equal(after({ type: "load", track: third, position: 4000 }).position, 100);
});

test("a remembered place is offered until the sound plays or moves", () => {
  const remembered = after({ type: "load", track: third, position: 40 });
  assert.equal(remembered.resumeFrom, 40);
  assert.equal(reducePlayer(remembered, { type: "duration", duration: 101 }).resumeFrom, 40);
  assert.equal(reducePlayer(remembered, { type: "play" }).resumeFrom, null);
  assert.equal(reducePlayer(remembered, { type: "seek", position: 0 }).resumeFrom, null);
  assert.equal(reducePlayer(remembered, { type: "load", track: fourth }).resumeFrom, null);
});

test("another device went on: a paused lesson moves there and offers it, and one that plays is left alone", () => {
  const paused = after({ type: "load", track: third, position: 40 }, { type: "play" }, { type: "playing" }, { type: "paused" }, { type: "restore", position: 70.5 });
  assert.deepEqual([paused.position, paused.resumeFrom, paused.status], [70.5, 70.5, "paused"]);
  for (const event of [{ type: "playing" }, { type: "ended" }, { type: "failed" }] as const) {
    const busy = after({ type: "load", track: third, position: 40 }, event);
    assert.equal(reducePlayer(busy, { type: "restore", position: 70 }), busy);
  }
  assert.equal(after({ type: "restore", position: 70 }).position, 0);
});

test("a lesson that the player lets go of leaves only the speed", () => {
  const playing = after({ type: "load", track: third, position: 40 }, { type: "speed", speed: 1.5 }, { type: "play" });
  assert.deepEqual(reducePlayer(playing, { type: "unload" }), { ...initialPlayer, speed: 1.5 });
});

test("a press plays, and the element says when it is heard, waits and pauses", () => {
  let state = after({ type: "load", track: third }, { type: "play" });
  assert.equal(state.status, "loading");
  assert.ok(isRunning(state), "the button pauses while the sound is on its way");
  state = reducePlayer(state, { type: "playing" });
  assert.equal(state.status, "playing");
  assert.equal(reducePlayer(state, { type: "waiting" }).status, "loading");
  assert.equal(reducePlayer(state, { type: "paused" }).status, "paused");
});

test("nothing happens before a lesson is loaded, except the speed", () => {
  for (const event of [{ type: "play" }, { type: "seek", position: 5 }, { type: "ended" }, { type: "failed" }] as const) {
    assert.equal(after(event), initialPlayer);
  }
  assert.equal(after({ type: "speed", speed: 2 }).speed, 2);
});

test("a place is kept inside the sound, at both ends", () => {
  assert.equal(clampPosition(10 - 15, 100), 0);
  assert.equal(clampPosition(95 + 15, 100), 100);
  assert.equal(clampPosition(50 + 15, 100), 65);
  assert.equal(clampPosition(5000, null), 5000);
  assert.equal(after({ type: "load", track: third }, { type: "seek", position: -3 }).position, 0);
  assert.equal(after({ type: "load", track: third }, { type: "seek", position: 300 }).position, 100);
});

test("the speeds go round in the drawn order, and stay with the next lesson", () => {
  let speed: Speed = 1;
  const order = SPEEDS.map(() => (speed = nextSpeed(speed)));
  assert.deepEqual(order, [1.25, 1.5, 1.75, 2, 0.75, 1]);
  assert.equal(after({ type: "load", track: third }, { type: "speed", speed: 1.5 }, { type: "load", track: fourth }).speed, 1.5);
});

test("at its end the sound stops; playing again starts over, and a seek only moves", () => {
  // The element pauses just before it says that it ended.
  const ended = after({ type: "load", track: third }, { type: "play" }, { type: "playing" }, { type: "paused" }, { type: "ended" });
  assert.equal(ended.status, "ended");
  assert.equal(ended.position, 100);
  assert.deepEqual([reducePlayer(ended, { type: "play" }).status, reducePlayer(ended, { type: "play" }).position], ["loading", 0]);
  assert.deepEqual([reducePlayer(ended, { type: "seek", position: 30 }).status, reducePlayer(ended, { type: "seek", position: 30 }).position], ["paused", 30]);
});

test("after an error the place is kept, and a retry goes on from it", () => {
  const failed = after(
    { type: "load", track: third },
    { type: "play" },
    { type: "playing" },
    { type: "time", position: 42 },
    { type: "failed" },
    { type: "paused" },
    { type: "time", position: 0 },
  );
  assert.deepEqual([failed.status, failed.position], ["error", 42]);
  const retried = reducePlayer(failed, { type: "retry" });
  assert.deepEqual([retried.status, retried.position], ["loading", 42]);
  assert.equal(reducePlayer(after({ type: "load", track: third }), { type: "retry" }).status, "paused");
});

test("one lesson at a time: another one replaces it, the same one is left alone", () => {
  const playing = after({ type: "load", track: third }, { type: "play" }, { type: "playing" }, { type: "time", position: 42 });
  assert.equal(reducePlayer(playing, { type: "load", track: { ...third } }), playing);
  assert.deepEqual(reducePlayer(playing, { type: "load", track: fourth }), {
    track: fourth,
    status: "paused",
    position: 0,
    duration: 200,
    speed: 1,
    resumeFrom: null,
  });
});

test("a length nobody measured comes from the file", () => {
  const state = after({ type: "load", track: { ...third, duration: null } });
  assert.equal(state.duration, null);
  assert.equal(reducePlayer(state, { type: "duration", duration: 61.5 }).duration, 61.5);
  assert.equal(reducePlayer(state, { type: "duration", duration: Number.POSITIVE_INFINITY }).duration, null);
  assert.equal(reducePlayer(state, { type: "duration", duration: Number.NaN }).duration, null);
});

test("a place is news only when it moved: what an element says after its pause is not, for hours later it would hide another device", () => {
  const paused = after({ type: "load", track: third }, { type: "play" }, { type: "playing" }, { type: "time", position: 60.4 }, { type: "paused" });
  assert.equal(hasMoved(null, paused), true);
  assert.equal(hasMoved({ id: "another", position: 60.4, ended: false }, paused), true);
  const kept = { id: third.id, position: 60.4, ended: false };
  assert.equal(hasMoved(kept, paused), false);
  assert.equal(hasMoved(kept, reducePlayer(paused, { type: "time", position: 60.7 })), false);
  assert.equal(hasMoved({ ...kept, position: 59.9 }, paused), false, "over the edge of a second too");
  assert.equal(hasMoved(kept, reducePlayer(paused, { type: "seek", position: 61.4 })), true);
  assert.equal(hasMoved(kept, reducePlayer(paused, { type: "seek", position: 20 })), true);
  assert.equal(hasMoved({ id: third.id, position: 199.8, ended: false }, after({ type: "load", track: { ...third, duration: 200 } }, { type: "play" }, { type: "ended" })), true);
  assert.equal(hasMoved(null, initialPlayer), false);
});
