import assert from "node:assert/strict";
import { test } from "node:test";
import { createCountdown, minuteToSay } from "./countdown";

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;

/** A phone: its clock can be moved, and `now` stands still while it sleeps. */
function phone() {
  const state = { now: 5_000, wall: 1_800_000_000_000 };
  const countdown = createCountdown({ now: () => state.now, wallClock: () => state.wall });
  return {
    state,
    countdown,
    pass(ms: number) {
      state.now += ms;
      state.wall += ms;
    },
    sleep(ms: number) {
      state.wall += ms;
    },
  };
}

test("it counts down from what the server said", () => {
  const { countdown, pass } = phone();
  countdown.told(20 * MINUTE, countdown.now());
  assert.equal(countdown.left(), 20 * MINUTE);
  pass(90_000);
  assert.equal(countdown.left(), 18.5 * MINUTE);
  pass(HOUR);
  assert.equal(countdown.left(), 0);
});

test("a clock that somebody moves by hours changes nothing, and only asks the server again (FR-027, SC-004)", () => {
  for (const moved of [3 * HOUR, -3 * HOUR]) {
    const { countdown, state, pass } = phone();
    countdown.told(20 * MINUTE, countdown.now());
    pass(MINUTE);
    assert.equal(countdown.jumped(), false);
    state.wall += moved;
    assert.equal(countdown.left(), 19 * MINUTE);
    assert.equal(countdown.jumped(), true);
    assert.equal(countdown.jumped(), false, "once for each jump");
  }
});

test("two clocks that drift apart slowly are no jump, and a second and a half neither", () => {
  const { countdown, state, pass } = phone();
  for (let minute = 0; minute < 60; minute += 1) {
    pass(MINUTE);
    state.wall += 50;
    assert.equal(countdown.jumped(), false);
  }
  state.wall += 1500;
  assert.equal(countdown.jumped(), false);
});

test("a phone that slept shows the right time as soon as the server answered", () => {
  const { countdown, pass, sleep } = phone();
  countdown.told(20 * MINUTE, countdown.now());
  sleep(5 * MINUTE);
  assert.equal(countdown.left(), 20 * MINUTE);
  assert.equal(countdown.jumped(), true);
  const asked = countdown.now();
  pass(300);
  countdown.told(15 * MINUTE - 200, asked);
  assert.equal(countdown.left(), 15 * MINUTE - 200);
});

test("a slow answer never gives time back", () => {
  const { countdown, pass } = phone();
  countdown.told(20 * MINUTE, countdown.now());
  let shown = countdown.left()!;
  for (const [way, back] of [[100, 100], [9000, 10], [10, 9000], [4000, 4000]]) {
    pass(20_000);
    const asked = countdown.now();
    const end = countdown.left()!;
    pass(way);
    const said = end - way;
    pass(back);
    countdown.told(said, asked);
    assert.ok(countdown.left()! <= shown, `${countdown.left()} after ${shown}`);
    assert.equal(countdown.left(), end - way - back);
    shown = countdown.left()!;
  }
});

test("where the first answer was slow, the next one takes away what was too much", () => {
  const { countdown, pass } = phone();
  const asked = countdown.now();
  // The server said it at once, and it took nine seconds back to the phone.
  pass(9000);
  countdown.told(20 * MINUTE, asked);
  assert.equal(countdown.left(), 20 * MINUTE);
  pass(20_000);
  const again = countdown.now();
  pass(50);
  countdown.told(20 * MINUTE - 29_000, again);
  assert.equal(countdown.left(), 20 * MINUTE - 29_000);
});

test("only the server gives more time, and then no more than it said", () => {
  const { countdown, pass } = phone();
  countdown.told(MINUTE, countdown.now());
  const asked = countdown.now();
  pass(100);
  countdown.told(5 * MINUTE, asked);
  assert.equal(countdown.left(), 5 * MINUTE - 100);
});

test("before the server said anything there is no time, and none that is over", () => {
  assert.equal(phone().countdown.left(), null);
});

test("the time is said at ten, five and one minutes, and not each second", () => {
  assert.equal(minuteToSay(10 * MINUTE + 400, 10 * MINUTE - 600), 10);
  assert.equal(minuteToSay(10 * MINUTE, 10 * MINUTE - 1000), null, "said when it was reached");
  assert.equal(minuteToSay(10 * MINUTE + 1, 10 * MINUTE), 10);
  assert.equal(minuteToSay(5 * MINUTE + 1000, 5 * MINUTE), 5);
  assert.equal(minuteToSay(61_000, 60_000), 1);
  assert.equal(minuteToSay(59_000, 58_000), null);
  assert.equal(minuteToSay(8 * MINUTE, 7 * MINUTE), null);
  // It slept: only what is true now.
  assert.equal(minuteToSay(12 * MINUTE, 4 * MINUTE), 5);
  assert.equal(minuteToSay(12 * MINUTE, 0), null);
  // A server that gives time back.
  assert.equal(minuteToSay(4 * MINUTE, 12 * MINUTE), null);
});
