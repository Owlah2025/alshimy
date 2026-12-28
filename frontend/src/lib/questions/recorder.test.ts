import assert from "node:assert/strict";
import test from "node:test";

import { isApple, kindFor, LONGEST_SECONDS, Recorder, secondsLeft, type Microphone, type RecorderState, type RecorderWorld } from "./recorder";

/** A browser with a clock that only the test moves. */
class FakeBrowser implements RecorderWorld {
  time = 0;
  microphones: FakeMicrophone[] = [];
  kinds = ["audio/webm;codecs=opus", "audio/mp4"];
  refusal: Error | null = null;
  isAble = true;
  refusesKind = false;
  isApple = false;
  awake: "yes" | "no" | "fails" = "yes";
  released = 0;
  states: RecorderState[] = [];
  private readonly timers = new Set<{ ms: number; next: number; run: () => void }>();
  private readonly watchers = new Set<(hidden: boolean) => void>();
  readonly recorder = new Recorder(this, (state) => this.states.push(state));

  able = () => this.isAble;
  apple = () => this.isApple;
  supports = (type: string) => this.kinds.includes(type);
  open = async () => {
    if (this.refusal) throw this.refusal;
    const microphone = new FakeMicrophone(this);
    this.microphones.push(microphone);
    return microphone;
  };
  keepAwake = async () => {
    if (this.awake === "fails") throw new Error("the battery is low");
    return this.awake === "yes" ? () => void (this.released += 1) : null;
  };
  now = () => this.time;
  every = (ms: number, run: () => void) => {
    const timer = { ms, next: this.time + ms, run };
    this.timers.add(timer);
    return () => void this.timers.delete(timer);
  };
  onHidden = (run: (hidden: boolean) => void) => {
    this.watchers.add(run);
    return () => void this.watchers.delete(run);
  };

  hide(hidden: boolean) {
    for (const watcher of [...this.watchers]) watcher(hidden);
  }
  /** Lets time pass. `asleep`: nothing of the page runs meanwhile. */
  pass(seconds: number, asleep = false) {
    const until = this.time + seconds * 1_000;
    while (!asleep && this.time < until) {
      this.time = Math.min(until, this.time + 50);
      for (const timer of [...this.timers]) {
        if (this.timers.has(timer) && this.time >= timer.next) {
          timer.next = this.time + timer.ms;
          timer.run();
        }
      }
    }
    this.time = until;
  }
  get state() {
    return this.states.at(-1);
  }
  get take() {
    assert.ok(this.state?.phase === "done", `it is ${this.state?.phase}`);
    return this.state.take;
  }
  get watching() {
    return this.timers.size + this.watchers.size;
  }
  async started() {
    this.recorder.start();
    await turns();
    assert.equal(this.state?.phase, "running");
    return this.microphones[this.microphones.length - 1];
  }
}

class FakeMicrophone implements Microphone {
  type = "";
  closed = 0;
  /** Whether the sound still comes, and whether the browser answers a stop. */
  hears = true;
  answers = true;
  trouble = () => {};
  ended = () => {};
  private stopPieces = () => {};
  constructor(private readonly browser: FakeBrowser) {}
  record = (type: string, onPiece: (piece: Blob) => void, onEnded: () => void) => {
    if (this.browser.refusesKind) throw new Error("NotSupportedError");
    this.type = type;
    let number = 0;
    const piece = () => onPiece(new Blob([`${(number += 1)},`]));
    this.stopPieces = this.browser.every(1_000, () => this.hears && piece());
    this.ended = () => {
      this.stopPieces();
      onEnded();
    };
    return {
      stop: () => {
        if (!this.answers) return;
        this.stopPieces();
        piece();
        onEnded();
      },
    };
  };
  onTrouble = (run: () => void) => void (this.trouble = run);
  close = () => {
    this.closed += 1;
    this.stopPieces();
  };
}

async function turns() {
  for (let turn = 0; turn < 5; turn += 1) await new Promise((resolve) => setImmediate(resolve));
}

function named(name: string): Error {
  return Object.assign(new Error(name), { name });
}

test("each browser records the kind that suits it", () => {
  const kind = (apple: boolean, ...kinds: string[]) => kindFor({ apple: () => apple, supports: (type) => kinds.includes(type) });
  assert.equal(kind(true, "audio/webm;codecs=opus", "audio/mp4"), "audio/mp4");
  assert.equal(kind(false, "audio/webm;codecs=opus", "audio/mp4"), "audio/webm;codecs=opus");
  assert.equal(kind(false, "audio/mp4"), "audio/mp4");
  assert.equal(kind(false, "audio/ogg;codecs=opus"), "audio/ogg;codecs=opus");
  assert.equal(kind(false, "audio/wav"), null);
});

test("Apple's engine is known on every iPhone, and nothing else is taken for it", () => {
  const safari = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Mobile/15E148 Safari/604.1";
  const chrome = "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36";
  assert.equal(isApple(safari), true);
  assert.equal(isApple(safari.replace("Version/18.5", "CriOS/143.0.0.0")), true);
  assert.equal(isApple(chrome), false);
  assert.equal(isApple("Mozilla/5.0 (X11; Linux x86_64; rv:145.0) Gecko/20100101 Firefox/145.0"), false);
});

test("what was said is there after «إيقاف», and the microphone is let go", async () => {
  const browser = new FakeBrowser();
  const microphone = await browser.started();
  assert.deepEqual(browser.states[0], { phase: "asking" });
  assert.equal(microphone.type, "audio/webm;codecs=opus");
  browser.pass(12.3);
  assert.deepEqual(browser.state, { phase: "running", seconds: 12, awake: true });
  browser.recorder.stop();
  const { file, seconds, end } = browser.take;
  assert.deepEqual([file.name, file.type, seconds, end], ["recording.webm", "audio/webm", 12, "pressed"]);
  assert.equal(await file.text(), "1,2,3,4,5,6,7,8,9,10,11,12,13,");
  assert.deepEqual([microphone.closed, browser.released, browser.watching], [1, 1, 0]);
});

test("an iPhone gives a file that the server knows by its ending", async () => {
  const browser = new FakeBrowser();
  browser.isApple = true;
  await browser.started();
  browser.pass(2);
  browser.recorder.stop();
  assert.deepEqual([browser.take.file.name, browser.take.file.type], ["recording.m4a", "audio/mp4"]);
});

test("ten minutes are the limit, and the last half minute is counted", async () => {
  assert.deepEqual([569, 570, 599, 600].map(secondsLeft), [null, 30, 1, null]);
  const browser = new FakeBrowser();
  await browser.started();
  browser.pass(LONGEST_SECONDS - 1);
  assert.equal(browser.state?.phase, "running");
  browser.pass(1.5);
  assert.deepEqual([browser.take.end, browser.take.seconds], ["limit", 600]);
});

const interruptions: [string, (browser: FakeBrowser, microphone: FakeMicrophone) => void][] = [
  ["the track is muted or ends", (_, microphone) => microphone.trouble()],
  ["the recorder ends by itself", (_, microphone) => microphone.ended()],
  [
    "the page is hidden",
    (browser) => {
      browser.hide(true);
      browser.pass(1.5);
    },
  ],
];
for (const [name, interrupt] of interruptions) {
  test(`what was said is kept when ${name}`, async () => {
    const browser = new FakeBrowser();
    const microphone = await browser.started();
    browser.pass(134);
    interrupt(browser, microphone);
    assert.equal(browser.take.end, "interrupted");
    assert.ok(Math.abs(browser.take.seconds - 134) <= 2, `${browser.take.seconds} seconds`);
    assert.ok(browser.take.file.size > 134);
    assert.deepEqual([microphone.closed, browser.watching], [1, 0]);
  });
}

test("a page that is hidden for a moment goes on", async () => {
  const browser = new FakeBrowser();
  await browser.started();
  browser.pass(5);
  browser.hide(true);
  browser.pass(0.5);
  browser.hide(false);
  browser.pass(5);
  assert.deepEqual(browser.state, { phase: "running", seconds: 10, awake: true });
});

test("no new piece for three seconds ends it at the last piece", async () => {
  const browser = new FakeBrowser();
  const microphone = await browser.started();
  browser.pass(20);
  microphone.hears = false;
  browser.pass(2.5);
  assert.equal(browser.state?.phase, "running");
  browser.pass(1);
  assert.deepEqual([browser.take.end, browser.take.seconds], ["interrupted", 20]);
});

test("a phone that slept says where the recording broke off, not how long it slept", async () => {
  const browser = new FakeBrowser();
  await browser.started();
  browser.pass(60);
  browser.hide(true);
  browser.pass(900, true);
  browser.hide(false);
  assert.deepEqual([browser.take.end, browser.take.seconds], ["interrupted", 60]);
});

test("a recorder that does not answer any more does not keep what was said", async () => {
  const browser = new FakeBrowser();
  const microphone = await browser.started();
  browser.pass(8);
  microphone.answers = false;
  microphone.hears = false;
  browser.recorder.stop();
  assert.equal(browser.state?.phase, "running");
  browser.pass(2.5);
  assert.deepEqual([browser.take.end, browser.take.seconds], ["pressed", 8]);
  assert.equal(await browser.take.file.text(), "1,2,3,4,5,6,7,8,");
});

test("it says why it cannot record", async () => {
  for (const [name, phase] of [["NotAllowedError", "refused"], ["SecurityError", "refused"], ["NotFoundError", "missing"], ["NotReadableError", "missing"]] as const) {
    const browser = new FakeBrowser();
    browser.refusal = named(name);
    browser.recorder.start();
    await turns();
    assert.deepEqual(browser.states, [{ phase: "asking" }, { phase }], name);
    // The next press asks again.
    browser.refusal = null;
    await browser.started();
  }
  for (const change of [(browser: FakeBrowser) => void (browser.isAble = false), (browser: FakeBrowser) => void (browser.kinds = [])]) {
    const browser = new FakeBrowser();
    change(browser);
    browser.recorder.start();
    assert.deepEqual(browser.states, [{ phase: "cannot" }]);
  }
});

test("a browser that refuses its own kind after all says that it cannot, and lets go", async () => {
  const browser = new FakeBrowser();
  browser.refusesKind = true;
  browser.recorder.start();
  await turns();
  assert.deepEqual(browser.state, { phase: "cannot" });
  assert.deepEqual([browser.microphones[0].closed, browser.watching], [1, 0]);
});

test("a microphone that gives nothing gives no recording", async () => {
  const browser = new FakeBrowser();
  const microphone = await browser.started();
  microphone.hears = false;
  microphone.ended();
  assert.deepEqual(browser.state, { phase: "missing" });
});

test("a screen that goes dark by itself is said", async () => {
  for (const awake of ["no", "fails"] as const) {
    const browser = new FakeBrowser();
    browser.awake = awake;
    await browser.started();
    assert.deepEqual(browser.state, { phase: "running", seconds: 0, awake: false });
  }
});

test("leaving lets go of the microphone, also while the browser still asks", async () => {
  const browser = new FakeBrowser();
  const microphone = await browser.started();
  browser.pass(3);
  browser.recorder.drop();
  assert.deepEqual([browser.state, microphone.closed, browser.released, browser.watching], [{ phase: "idle" }, 1, 1, 0]);

  const asking = new FakeBrowser();
  asking.recorder.start();
  asking.recorder.drop();
  await turns();
  assert.deepEqual(asking.state, { phase: "idle" });
  assert.deepEqual([asking.microphones[0].closed, asking.watching], [1, 0]);
});

test("a second press changes nothing while it runs", async () => {
  const browser = new FakeBrowser();
  await browser.started();
  browser.recorder.start();
  await turns();
  assert.equal(browser.microphones.length, 1);
});
