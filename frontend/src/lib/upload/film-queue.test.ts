import assert from "node:assert/strict";
import test from "node:test";

import { ProblemError } from "../api/problem";
import { FilmQueue, SENT_NOTE_MS } from "./film-queue";
import { sha256OfBlob } from "./sha256";
import { UploadError, type UploadDeps } from "./upload";

const PART = 64;

function film(name: string, parts = 2): File {
  const content = new Uint8Array(PART * parts);
  content.set([0, 0, 0, 24, ...new TextEncoder().encode("ftypisom"), 0, 0, 2, 0]);
  return new File([content], name, { lastModified: 1 });
}

/** A server that keeps parts for every lesson, and a line that the test opens and closes. */
class Fake {
  uploads = new Map<string, { itemID: string; parts: number[] }>();
  sent: string[] = [];
  asked = 0;
  opens = 0;
  fail: (path: string) => Error | null = () => null;
  /** Resolves to let one part through. */
  gate: Promise<void> = Promise.resolve();
  timers: (() => void)[] = [];
  private ids = 0;
  private readonly memory = new Map<string, string>();

  readonly deps: UploadDeps = {
    request: async (method, path, options) => {
      const failure = this.fail(path);
      if (failure) throw failure;
      const answer = (id: string) => ({
        asset_version_id: id,
        upload_id: id,
        storage_object_key: id,
        part_size_bytes: PART,
        status: "ACTIVE",
        parts: this.uploads.get(id)!.parts.map((number) => ({ part_number: number, etag: `"${number}"`, size_bytes: PART })),
      });
      if (path === "/uploads") {
        const body = options!.body as { client_request_id: string; item_id: string };
        this.opens += 1;
        if (!this.uploads.has(body.client_request_id)) this.uploads.set(body.client_request_id, { itemID: body.item_id, parts: [] });
        return answer(body.client_request_id) as never;
      }
      const [, , id] = path.split("/");
      if (path.endsWith("/multipart")) return answer(id) as never;
      if (path.includes("/parts/")) return { url: path } as never;
      return {} as never;
    },
    putPart: async (url, _body, onSent, signal) => {
      const [, , id, , , number] = url.split("/");
      await Promise.race([
        this.gate,
        new Promise((_, reject) => signal.addEventListener("abort", () => reject(signal.reason))),
      ]);
      signal.throwIfAborted();
      this.sent.push(`${this.uploads.get(id)!.itemID} ${number}`);
      this.uploads.get(id)!.parts.push(Number(number));
      onSent(PART);
    },
    sleep: async (_, signal) => {
      await new Promise((resolve) => setImmediate(resolve));
      signal.throwIfAborted();
    },
    after: (ms, run) => {
      if (ms === SENT_NOTE_MS) this.timers.push(run);
      return () => undefined;
    },
    digest: sha256OfBlob,
    memory: {
      getItem: (key) => this.memory.get(key) ?? null,
      setItem: (key, value) => void this.memory.set(key, value),
      removeItem: (key) => void this.memory.delete(key),
    },
    newID: () => `id-${(this.ids += 1)}`,
  };

  readonly queue = new FilmQueue(this.deps, () => (this.asked += 1));

  /** A closed line, and the way to open it. */
  close(): () => void {
    let open = () => undefined as void;
    this.gate = new Promise((resolve) => (open = resolve));
    return () => open();
  }

  add(itemID: string, parts?: number, requestID?: string) {
    const goesOn = requestID ? { requestID, assetID: requestID } : undefined;
    return this.queue.add({ itemID, href: `/admin/items/${itemID}`, file: film(`${itemID}.mp4`, parts), goesOn });
  }

  states() {
    return this.queue.jobs().map((job) => `${job.itemID} ${job.status}`);
  }
}

async function settled() {
  for (let turn = 0; turn < 60; turn += 1) await new Promise((resolve) => setImmediate(resolve));
}

test("films are sent one after the other, in the order they were chosen", async () => {
  const fake = new Fake();
  const open = fake.close();
  await fake.add("a");
  await fake.add("b");
  await settled();
  assert.deepEqual(fake.states(), ["a sending", "b queued"]);
  assert.equal(fake.opens, 1, "the second lesson does not wait for a film that nobody sends yet");
  assert.equal(fake.queue.busy, true);
  assert.deepEqual(fake.queue.position, { at: 1, of: 2 });
  assert.equal(fake.queue.jobOf("b")?.status, "queued");
  open();
  await settled();
  assert.deepEqual(fake.sent, ["a 1", "a 2", "b 1", "b 2"]);
  assert.deepEqual(fake.states(), ["a sent", "b sent"]);
  assert.equal(fake.queue.busy, false);
  assert.deepEqual(fake.queue.position, { at: 2, of: 2 });
  await fake.add("c");
  assert.deepEqual(fake.queue.position, { at: 1, of: 1 }, "what is over does not count for the next one");
  await settled();
  fake.timers.forEach((run) => run());
  assert.deepEqual(fake.states(), [], "the note about a film that arrived goes by itself");
});

test("a film that stands still keeps its place and holds the others", async () => {
  const fake = new Fake();
  const open = fake.close();
  await fake.add("a", 3);
  await fake.add("b");
  await settled();
  await fake.queue.pause("a");
  open();
  await settled();
  assert.deepEqual(fake.states(), ["a stopped", "b queued"]);
  assert.deepEqual(fake.sent, []);

  fake.queue.goOn("a");
  await settled();
  assert.deepEqual(fake.states(), ["a sent", "b sent"]);
  assert.equal(fake.uploads.size, 2, "going on is the same upload");

  // Letting go of the first one lets the next begin.
  const other = new Fake();
  other.close();
  await other.add("a");
  await other.add("b");
  await settled();
  await other.queue.pause("a");
  other.gate = Promise.resolve();
  await other.queue.drop("a");
  await settled();
  assert.deepEqual(other.states(), ["b sent"]);
});

test("a connection that does not come back stops the film, and it goes on with what is missing", async () => {
  const fake = new Fake();
  let parts = 0;
  fake.fail = (path) => (path.includes("/parts/") && (parts += 1) > 4 ? new Error("the connection dropped") : null);
  await fake.add("a", 6);
  await settled();
  const [stopped] = fake.queue.jobs();
  assert.equal(stopped.status, "stopped");
  assert.ok(stopped.error instanceof UploadError && stopped.error.code === "INTERRUPTED");
  assert.equal(stopped.sentBytes, 4 * PART);
  fake.fail = () => null;
  fake.sent = [];
  fake.queue.goOn("a");
  await settled();
  assert.deepEqual(fake.sent.sort(), ["a 5", "a 6"]);
  assert.deepEqual(fake.states(), ["a sent"]);
});

test("a film that is refused lets the next one go, and one that lost its lesson does not begin again", async () => {
  const problem = (status: number, code: string) => new ProblemError({ type: "about:blank", title: code, status, code });
  for (const [status, expected] of [[409, "failed"], [404, "failed"], [422, "failed"], [401, "stopped"]] as const) {
    const fake = new Fake();
    let refused = false;
    fake.fail = (path) => {
      if (refused || !path.includes("/parts/")) return null;
      refused = true;
      return problem(status, "X");
    };
    await fake.add("a", 1);
    await fake.add("b", 1);
    await settled();
    assert.deepEqual(fake.states(), [`a ${expected}`, expected === "failed" ? "b sent" : "b queued"], String(status));
    fake.queue.goOn("a");
    await settled();
    assert.equal(fake.states()[0], expected === "failed" ? "a failed" : "a sent");
  }
});

test("another film for the same lesson takes the place of the first", async () => {
  const fake = new Fake();
  const open = fake.close();
  await fake.add("a");
  await settled();
  const [first] = fake.queue.jobs();
  await fake.queue.add({ itemID: "a", href: "/", file: film("better.mp4") });
  open();
  await settled();
  const [second] = fake.queue.jobs();
  assert.equal(fake.queue.jobs().length, 1);
  assert.equal(second.name, "better.mp4");
  assert.notEqual(second.assetID, first.assetID);
  assert.equal(second.status, "sent");
});

test("a file that is no film is refused before it takes a place", async () => {
  const fake = new Fake();
  const open = fake.close();
  await fake.add("a");
  await assert.rejects(
    fake.queue.add({ itemID: "a", href: "/", file: new File(["hello, this is a text"], "a.mp4") }),
    (error: unknown) => error instanceof UploadError && error.code === "NOT_A_VIDEO",
  );
  open();
  await settled();
  assert.deepEqual(fake.states(), ["a sent"], "and the film that is on its way stays");
});

test("an upload from another device goes on under its own number", async () => {
  const fake = new Fake();
  fake.uploads.set("theirs", { itemID: "a", parts: [1] });
  await fake.add("a", 3, "theirs");
  await settled();
  assert.deepEqual(fake.sent.sort(), ["a 2", "a 3"]);
  assert.equal(fake.uploads.size, 1);
});

test("an upload that goes on and waits for its turn is known already, so that it can be taken from the server", async () => {
  const fake = new Fake();
  fake.close();
  await fake.add("a");
  await fake.queue.add({ itemID: "b", href: "/admin/items/b", file: film("b.mp4"), goesOn: { requestID: "theirs", assetID: "asset-of-b" } });
  await settled();
  assert.deepEqual(fake.states(), ["a sending", "b queued"]);
  assert.equal(fake.queue.jobOf("b")?.assetID, "asset-of-b");
});

test("everything stops with the session, and listeners hear of each change", async () => {
  const fake = new Fake();
  fake.close();
  let heard = 0;
  const forget = fake.queue.subscribe(() => (heard += 1));
  await fake.add("a");
  await fake.add("b");
  await settled();
  const before = fake.queue.jobs();
  assert.equal(before, fake.queue.jobs(), "the same list until something changes");
  fake.queue.stopAll();
  await settled();
  assert.deepEqual(fake.states(), ["a stopped", "b stopped"]);
  assert.equal(fake.queue.busy, false);
  assert.ok(heard > 2 && fake.asked > 0);
  forget();
  const count = heard;
  await fake.queue.drop("a");
  assert.equal(heard, count);
});
