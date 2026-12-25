import assert from "node:assert/strict";
import test from "node:test";

import type { Item, LessonVideoUpload, VideoUpload } from "../api/content";
import { ProblemError } from "../api/problem";
import { FilmWatch, WATCH_MS, type WatchNews } from "./film-watch";

function upload(assetID: string, status: VideoUpload["status"] = "waiting", percent: number | null = null): VideoUpload {
  return { asset_id: assetID, status, percent, filename: "a.mp4", size_bytes: 1, before: null, reason: null, retryable: false, mine: true, resume: null, url: null };
}
const lesson = (id: string, film: VideoUpload | null) => ({ id, video_upload: film }) as Item;
const onTheWay = (itemID: string, film: VideoUpload) => ({ item_id: itemID, upload: film }) as LessonVideoUpload;

async function settled() {
  for (let turn = 0; turn < 20; turn += 1) await new Promise((resolve) => setImmediate(resolve));
}

class Fake {
  films: LessonVideoUpload[] | Error = [];
  items = new Map<string, Item | Error>();
  loads = 0;
  reads: string[] = [];
  news: WatchNews[] = [];
  timer: { ms: number; run: () => void } | null = null;
  hold: Promise<void> = Promise.resolve();

  readonly watch = new FilmWatch(
    {
      load: async () => {
        this.loads += 1;
        const { films } = this;
        await this.hold;
        if (films instanceof Error) throw films;
        return films;
      },
      read: async (itemID) => {
        this.reads.push(itemID);
        const item = this.items.get(itemID);
        if (!item || item instanceof Error) throw item ?? new Error("no answer");
        return item;
      },
      after: (ms, run) => {
        const timer = { ms, run };
        this.timer = timer;
        return () => {
          if (this.timer === timer) this.timer = null;
        };
      },
    },
    (news) => this.news.push(news),
  );

  async pass() {
    const { timer } = this;
    assert.ok(timer, "a question is waiting");
    this.timer = null;
    timer.run();
    await settled();
    return timer.ms;
  }
}

test("nobody is asked while no film is on its way, or while the page is behind another", async () => {
  const fake = new Fake();
  fake.watch.follow([lesson("a", null), lesson("b", upload("1", "failed")), lesson("c", upload("2", "no_sound"))]);
  fake.watch.show(true);
  assert.equal(fake.timer, null);
  fake.watch.show(false);
  fake.watch.follow([lesson("a", upload("1"))]);
  assert.equal(fake.timer, null);
  fake.films = [onTheWay("a", upload("1"))];
  fake.watch.show(true);
  assert.equal(await fake.pass(), 0, "coming back to the page asks at once");
  assert.equal(await fake.pass(), WATCH_MS);
  fake.watch.stop();
  assert.equal(fake.timer, null);
  assert.equal(fake.loads, 2);
});

test("one question serves every lesson, and a film that left the answer has its lesson read", async () => {
  const fake = new Fake();
  fake.watch.follow([lesson("a", upload("1")), lesson("b", upload("2")), lesson("c", null)]);
  fake.watch.show(true);
  const arrived = lesson("b", null);
  fake.items.set("b", arrived);
  fake.films = [onTheWay("a", upload("1", "preparing", 40)), onTheWay("other", upload("9"))];
  await fake.pass();
  assert.equal(fake.loads, 1);
  assert.deepEqual(fake.reads, ["b"]);
  assert.deepEqual(fake.news, [{ itemID: "a", upload: upload("1", "preparing", 40) }, { itemID: "b", item: arrived }]);
  fake.watch.follow([lesson("a", upload("1", "failed")), arrived]);
  assert.equal(fake.timer, null, "nothing is on its way any more");
});

test("a server that does not answer is no news", async () => {
  const fake = new Fake();
  fake.watch.follow([lesson("a", upload("1"))]);
  fake.watch.show(true);
  fake.films = new Error("no answer");
  await fake.pass();
  assert.deepEqual([fake.news, fake.reads], [[], []]);
  // The film left the answer, and then its lesson cannot be read: that is asked again too.
  fake.films = [];
  await fake.pass();
  assert.deepEqual([fake.news, fake.reads], [[], ["a"]]);
  fake.items.set("a", lesson("a", null));
  await fake.pass();
  assert.equal(fake.news.length, 1);
});

test("an answer from before the page changed is not taken", async () => {
  const fake = new Fake();
  let answer = () => undefined as void;
  fake.watch.follow([lesson("a", upload("old"))]);
  fake.watch.show(true);
  fake.films = [onTheWay("a", upload("old", "preparing", 5))];
  fake.hold = new Promise((resolve) => (answer = resolve));
  await fake.pass();
  // Somebody took the film away and sends another one.
  fake.watch.follow([lesson("a", upload("new", "uploading"))]);
  answer();
  await settled();
  assert.deepEqual([fake.news, fake.reads], [[], []]);
  assert.equal(fake.timer?.ms, WATCH_MS);
});

test("a change by this browser is read at once, also for a lesson that waited for nothing", async () => {
  const fake = new Fake();
  fake.watch.show(true);
  fake.watch.follow([lesson("a", null)]);
  const now = lesson("a", upload("1", "uploading"));
  fake.items.set("a", now);
  fake.watch.refresh("a");
  assert.equal(await fake.pass(), 0);
  assert.deepEqual([fake.loads, fake.news], [0, [{ itemID: "a", item: now }]]);

  // A lesson that somebody deleted is not asked for again and again.
  fake.items.set("a", new ProblemError({ type: "about:blank", title: "", status: 404, code: "NOT_FOUND" }));
  fake.watch.refresh("a");
  await fake.pass();
  assert.equal(fake.timer, null);
});
