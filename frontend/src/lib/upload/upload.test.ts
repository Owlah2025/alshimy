import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import test from "node:test";

import { ProblemError } from "../api/problem";
import { sha256OfBlob } from "./sha256";
import {
  acceptOf,
  checkFilm,
  contentTypeOf,
  PARALLEL_PARTS,
  retryProcessing,
  sendFilm,
  STALL_MS,
  uploadFile,
  UploadError,
  type UploadDeps,
  type UploadProgress,
} from "./upload";

const PART = 1024;

function problem(status: number, code: string, violation?: string): ProblemError {
  return new ProblemError({
    type: "about:blank",
    title: code,
    status,
    code,
    errors: violation ? [{ code: violation }] : undefined,
  });
}

function mp3(bytes: number, name = "lesson-3.mp3"): File {
  const content = new Uint8Array(bytes).map((_, index) => (index * 31) % 251);
  return new File([content], name, { lastModified: 1 });
}

/** Lets everything that waits for nothing but its turn run. */
async function settled() {
  for (let turn = 0; turn < 20; turn += 1) await new Promise((resolve) => setImmediate(resolve));
}

/** A film as far as its first bytes tell. */
function film(bytes: number, brand = "isom", name = "درس تجريبي.mp4"): File {
  const content = new Uint8Array(bytes).map((_, index) => (index * 31) % 251);
  content.set([0, 0, 0, 24, ...new TextEncoder().encode(`ftyp${brand}`), 0, 0, 2, 0]);
  return new File([content], name, { lastModified: 1 });
}

/** The API and storage as the upload sees them, keeping the parts it was sent. */
class FakeServer {
  stored = new Map<number, Uint8Array>();
  opened: string[] = [];
  sentParts: number[] = [];
  completed: Record<string, unknown>[] = [];
  statuses: object[] = [{ status: "processing" }, { status: "ready", duration_sec: 3 }];
  uploadStatus = "ACTIVE";
  waits: number[] = [];
  inFlight = 0;
  mostInFlight = 0;
  retried = 0;
  dropPart: (number: number) => boolean = () => false;
  refuse: (method: string, path: string) => Error | null = () => null;
  /** A part that hangs: it moves only when the test says so. */
  hang: (number: number, move: (bytes: number) => void) => boolean = () => false;
  now = 0;
  timers = new Set<{ at: number; run: () => void }>();
  bodies: Record<string, unknown>[] = [];
  readonly memory = new Map<string, string>();
  private ids = 0;

  private parts() {
    return [...this.stored].map(([number, bytes]) => ({
      part_number: number,
      etag: `"etag-${number}"`,
      size_bytes: bytes.length,
    }));
  }

  readonly deps: UploadDeps = {
    request: async (method, path, options) => {
      const refusal = this.refuse(method, path);
      if (refusal) throw refusal;
      const ticket = {
        asset_version_id: "asset",
        upload_id: "upload",
        storage_object_key: "quarantine/key",
        part_size_bytes: PART,
        status: this.uploadStatus,
        parts: this.parts(),
      };
      if (method === "POST" && path === "/uploads") {
        this.opened.push((options!.body as { client_request_id: string }).client_request_id);
        this.bodies.push(options!.body as Record<string, unknown>);
        return ticket as never;
      }
      if (path === "/uploads/asset/multipart") return ticket as never;
      if (path.includes("/multipart/parts/")) return { url: `https://storage.test/${path.split("/").pop()}` } as never;
      if (path.endsWith("/completions")) {
        this.completed.push(options!.body as Record<string, unknown>);
        return {} as never;
      }
      if (path === "/uploads/asset/retry") {
        this.retried += 1;
        return {} as never;
      }
      if (path === "/uploads/asset") return (this.statuses.length > 1 ? this.statuses.shift() : this.statuses[0]) as never;
      throw new Error(`unexpected ${method} ${path}`);
    },
    putPart: async (url, body, onSent, signal) => {
      const number = Number(url.split("/").pop());
      this.sentParts.push(number);
      this.inFlight += 1;
      this.mostInFlight = Math.max(this.mostInFlight, this.inFlight);
      try {
        const bytes = new Uint8Array(await body.arrayBuffer());
        if (this.hang(number, onSent)) {
          await new Promise((_, reject) => signal.addEventListener("abort", () => reject(signal.reason)));
        }
        onSent(Math.floor(bytes.length / 2));
        await new Promise((resolve) => setImmediate(resolve));
        if (this.dropPart(number)) throw new Error("the connection dropped");
        onSent(bytes.length);
        this.stored.set(number, bytes);
      } finally {
        this.inFlight -= 1;
      }
    },
    sleep: async (ms, signal) => {
      this.waits.push(ms);
      await new Promise((resolve) => setImmediate(resolve));
      signal.throwIfAborted();
    },
    after: (ms, run) => {
      const timer = { at: this.now + ms, run };
      this.timers.add(timer);
      return () => void this.timers.delete(timer);
    },
    digest: sha256OfBlob,
    memory: {
      getItem: (key) => this.memory.get(key) ?? null,
      setItem: (key, value) => void this.memory.set(key, value),
      removeItem: (key) => void this.memory.delete(key),
    },
    newID: () => `id-${(this.ids += 1)}`,
  };

  /** Moves the clock and runs what is due. */
  async pass(ms: number) {
    this.now += ms;
    for (const timer of [...this.timers]) {
      if (timer.at > this.now) continue;
      this.timers.delete(timer);
      timer.run();
    }
    await settled();
  }

  film(file: File, requestID?: string, signal = new AbortController().signal) {
    const opened: { requestID: string; assetID: string }[] = [];
    const sent: number[] = [];
    const target = { itemID: "lesson", requestID, onOpened: (upload: (typeof opened)[number]) => void opened.push(upload) };
    return { opened, sent, done: sendFilm(this.deps, file, target, (bytes) => void sent.push(bytes), signal) };
  }

  upload(file: File, signal = new AbortController().signal, onProgress: (p: UploadProgress) => void = () => undefined) {
    return uploadFile(this.deps, "AUDIO", file, onProgress, signal);
  }
}

test("the streamed SHA-256 equals the standard one at every padding boundary", async () => {
  for (const size of [0, 1, 55, 56, 63, 64, 65, 119, 120, 128, 1000, 70_001]) {
    const file = mp3(size);
    const expected = createHash("sha256").update(new Uint8Array(await file.arrayBuffer())).digest("hex");
    for (const slice of [7, 64, 4096]) assert.equal(await sha256OfBlob(file, undefined, slice), expected, `${size}/${slice}`);
  }
});

test("a file travels in parallel parts, is completed with its digest, and waited for until ready", async () => {
  const server = new FakeServer();
  const file = mp3(PART * 7 + 10);
  const progress: UploadProgress[] = [];
  const uploaded = await server.upload(file, undefined, (step) => progress.push(step));

  assert.deepEqual(uploaded, { assetID: "asset", durationSec: 3 });
  assert.deepEqual([...server.sentParts].sort((a, b) => a - b), [1, 2, 3, 4, 5, 6, 7, 8]);
  assert.equal(server.mostInFlight, PARALLEL_PARTS);
  const [completion] = server.completed;
  assert.deepEqual((completion.parts as { part_number: number }[]).map((part) => part.part_number), [1, 2, 3, 4, 5, 6, 7, 8]);
  assert.equal(completion.sha256_hex, await sha256OfBlob(file));
  const sending = progress.filter((step) => step.phase === "uploading") as { sentBytes: number }[];
  assert.equal(sending.at(-1)!.sentBytes, file.size);
  assert.deepEqual(progress.at(-1), { phase: "processing" });
  assert.equal(server.memory.size, 0, "a finished upload is forgotten");
});

// SC-002: one network interruption costs the dropped part and nothing else.
test("a dropped part is sent again without re-sending the finished ones", async () => {
  const server = new FakeServer();
  let drops = 2;
  server.dropPart = (number) => number === 4 && drops-- > 0;
  await server.upload(mp3(PART * 6));
  const times = (number: number) => server.sentParts.filter((sent) => sent === number).length;
  assert.equal(times(4), 3);
  for (const number of [1, 2, 3, 5, 6]) assert.equal(times(number), 1, `part ${number}`);
  assert.ok(server.waits.length > 0, "it waits before trying again");
});

test("a connection that never returns ends as INTERRUPTED, and starting again sends only what is missing", async () => {
  const server = new FakeServer();
  server.dropPart = (number) => number >= 4;
  const file = mp3(PART * 6);
  await assert.rejects(server.upload(file), (error: unknown) => error instanceof UploadError && error.code === "INTERRUPTED");
  assert.deepEqual([...server.stored.keys()].sort(), [1, 2, 3]);

  server.dropPart = () => false;
  server.sentParts = [];
  await server.upload(file);
  assert.deepEqual([...server.sentParts].sort(), [4, 5, 6]);
  assert.equal(server.opened[0], server.opened[1], "the same upload is continued");
});

test("a remembered upload that has ended starts over instead of failing", async () => {
  for (const ended of ["refused", "ABORTED"]) {
    const server = new FakeServer();
    const file = mp3(PART);
    server.memory.set(`alshimy-upload:AUDIO:${file.name}:${file.size}:1`, "old");
    const request = server.deps.request;
    server.deps.request = async (method, path, options) => {
      const old = (options?.body as { client_request_id?: string } | undefined)?.client_request_id === "old";
      if (old && ended === "refused") throw problem(409, "UNSUPPORTED_STATE_TRANSITION");
      const answer = await request(method, path, options);
      return (old ? { ...(answer as object), status: ended } : answer) as never;
    };
    await server.upload(file);
    assert.equal(server.completed.length, 1);
    assert.notEqual(server.opened.at(-1), "old");
  }
});

test("stopping an upload sends nothing more and keeps it resumable", async () => {
  const server = new FakeServer();
  const controller = new AbortController();
  server.dropPart = (number) => {
    if (number === 2) controller.abort(new Error("left the page"));
    return false;
  };
  await assert.rejects(server.upload(mp3(PART * 9), controller.signal), /left the page/);
  assert.ok(server.sentParts.length <= PARALLEL_PARTS + 2);
  assert.equal(server.completed.length, 0);
  assert.equal(server.memory.size, 1);
});

test("a refusal is not retried", async () => {
  const cases: [string, string, UploadError["code"]][] = [
    ["/uploads", "FILE_TOO_LARGE", "FILE_TOO_LARGE"],
    ["/uploads", "FILE_TYPE_NOT_ALLOWED", "FILE_TYPE_NOT_ALLOWED"],
    ["/uploads/asset/multipart/completions", "CONTENT_TYPE_MISMATCH", "CONTENT_REFUSED"],
  ];
  for (const [refusedPath, violation, code] of cases) {
    const server = new FakeServer();
    server.refuse = (_, path) => (path === refusedPath ? problem(422, "VALIDATION_FAILED", violation) : null);
    await assert.rejects(server.upload(mp3(PART)), (error: unknown) => error instanceof UploadError && error.code === code);
    assert.deepEqual(server.waits, []);
  }
  const signedOut = new FakeServer();
  signedOut.refuse = () => problem(401, "UNAUTHENTICATED");
  await assert.rejects(signedOut.upload(mp3(PART)), ProblemError);
});

test("a file the server refuses after looking inside is told apart from one it could not prepare", async () => {
  const server = new FakeServer();
  server.statuses = [{ status: "failed", error: "CONTENT_TYPE_MISMATCH", retryable: false }];
  await assert.rejects(
    server.upload(mp3(PART)),
    (error: unknown) => error instanceof UploadError && error.code === "CONTENT_REFUSED" && !error.retryAssetID,
  );

  const slow = new FakeServer();
  slow.statuses = [{ status: "failed", error: "UNAVAILABLE", retryable: true }];
  await assert.rejects(
    slow.upload(mp3(PART)),
    (error: unknown) => error instanceof UploadError && error.code === "PROCESSING_FAILED" && error.retryAssetID === "asset",
  );
  slow.statuses = [{ status: "ready", duration_sec: 9 }];
  slow.sentParts = [];
  assert.deepEqual(await retryProcessing(slow.deps, "asset", new AbortController().signal), { assetID: "asset", durationSec: 9 });
  assert.equal(slow.retried, 1);
  assert.deepEqual(slow.sentParts, [], "the stored bytes are not sent again");
});

test("a recording that the server does not take says why, and is not offered again", async () => {
  for (const code of ["VOICE_FORMAT", "VOICE_TOO_LONG", "VOICE_SILENT"]) {
    const server = new FakeServer();
    server.statuses = [{ status: "failed", error: code, retryable: false }];
    await assert.rejects(server.upload(mp3(PART)), (error: unknown) => error instanceof UploadError && error.code === code && !error.retryAssetID);
  }
});

test("a recording is known by its ending, and by its type when it has none", () => {
  const typeOf = (name: string, type = "", size = 10) => {
    try {
      return contentTypeOf("VOICE", { name, type, size });
    } catch (error) {
      return (error as UploadError).code;
    }
  };
  assert.equal(typeOf("مذكرة.M4A", "audio/x-m4a"), "audio/mp4");
  assert.equal(typeOf("PTT-20261225-WA0001.opus"), "audio/ogg");
  assert.equal(typeOf("recording.webm", "video/webm"), "audio/webm");
  assert.equal(typeOf("recording", "audio/webm;codecs=opus"), "audio/webm");
  assert.equal(typeOf("recording", "audio/x-m4a"), "audio/mp4");
  assert.equal(typeOf("recording", "audio/wav"), "FILE_TYPE_NOT_ALLOWED");
  assert.equal(typeOf("film.mp4", "video/mp4"), "FILE_TYPE_NOT_ALLOWED");
  assert.equal(typeOf("a.mp3", "", 30 * 1024 * 1024), "audio/mpeg");
  assert.equal(typeOf("a.mp3", "", 30 * 1024 * 1024 + 1), "FILE_TOO_LARGE");
  assert.match(acceptOf("VOICE"), /\.m4a.*audio\/x-m4a/);
  // The other kinds go by the name alone, as before.
  assert.throws(() => contentTypeOf("AUDIO", { name: "sound", type: "audio/mpeg", size: 10 }), UploadError);
  assert.doesNotMatch(acceptOf("AUDIO"), /m4a/);
});

test("the obvious refusals are answered before anything is sent", () => {
  const refusal = (kind: Parameters<typeof contentTypeOf>[0], name: string, size: number) => {
    try {
      return contentTypeOf(kind, { name, size });
    } catch (error) {
      return (error as UploadError).code;
    }
  };
  assert.equal(refusal("AUDIO", "درس ٣.MP3", 10), "audio/mpeg");
  assert.equal(refusal("AUDIO", "lesson.mp4", 10), "FILE_TYPE_NOT_ALLOWED");
  assert.equal(refusal("AUDIO", "mp3", 10), "FILE_TYPE_NOT_ALLOWED");
  assert.equal(refusal("AUDIO", "long.mp3", 500 * 1024 * 1024), "audio/mpeg");
  assert.equal(refusal("AUDIO", "long.mp3", 500 * 1024 * 1024 + 1), "FILE_TOO_LARGE");
  assert.equal(refusal("DOCUMENT", "matn.pdf", 50 * 1024 * 1024 + 1), "FILE_TOO_LARGE");
  assert.equal(refusal("IMAGE", "cover.webp", 5 * 1024 * 1024), "image/webp");
  assert.equal(refusal("IMAGE", "cover.png", 0), "FILE_EMPTY");
});

// 005, FR-002: a slow line is not a dead one.
test("a part is given up after a minute without movement, and not before", async () => {
  const server = new FakeServer();
  let move: (bytes: number) => void = () => undefined;
  let hung = 0;
  server.hang = (number, onSent) => {
    if (number !== 2 || hung > 0) return false;
    hung += 1;
    move = onSent;
    return true;
  };
  const done = server.upload(mp3(PART * 3));
  await settled();
  assert.equal(server.timers.size, 1, "only the part that hangs is watched");

  // Ten minutes for one part, a few bytes every 59 seconds.
  for (let bytes = 1; bytes <= 10; bytes += 1) {
    move(bytes);
    await server.pass(STALL_MS - 1000);
  }
  assert.equal(server.sentParts.filter((part) => part === 2).length, 1);
  // The same number again is no movement.
  move(10);
  await server.pass(1000);
  await done;
  assert.equal(server.sentParts.filter((part) => part === 2).length, 2);
  assert.equal(server.timers.size, 0, "nothing is left to watch");
});

test("a film is known by its first bytes before anything is sent", async () => {
  for (const [name, brand] of [["a.mp4", "isom"], ["a.MOV", "qt  "], ["a.m4v", "M4V "], ["a.mov", "mp42"], ["a.mp4", "qt  "]]) {
    assert.equal(await checkFilm(film(64, brand, name)), name.toLowerCase().endsWith("mov") ? "video/quicktime" : "video/mp4", name + brand);
  }
  const code = async (file: File) => checkFilm(file).then(() => "taken", (error: UploadError) => error.code);
  assert.equal(await code(film(64, "heic")), "NOT_A_VIDEO");
  assert.equal(await code(mp3(64, "a.mp4")), "NOT_A_VIDEO");
  assert.equal(await code(new File([await film(64).slice(0, 12).arrayBuffer()], "a.mp4")), "NOT_A_VIDEO");
  assert.equal(await code(film(64, "isom", "a.mkv")), "FILE_TYPE_NOT_ALLOWED");
  assert.equal(await code(new File([], "a.mp4")), "FILE_EMPTY");
  const large = (size: number) => ({ name: "a.mp4", size, slice: () => film(64).slice(0, 16) });
  assert.equal(await checkFilm(large(4 * 1024 ** 3)), "video/mp4");
  await assert.rejects(checkFilm(large(4 * 1024 ** 3 + 1)), (error: UploadError) => error.code === "FILM_TOO_LARGE");

  const server = new FakeServer();
  await assert.rejects(server.film(mp3(64, "a.mp4")).done, UploadError);
  assert.deepEqual(server.opened, []);
  assert.match(acceptOf("VIDEO"), /\.mp4.*\.mov.*video\/quicktime/);
});

test("a film names its lesson, and nobody waits for its preparing", async () => {
  const server = new FakeServer();
  server.statuses = [{ status: "processing" }];
  const file = film(PART * 2 + 5);
  const sending = server.film(file);
  assert.equal(await sending.done, "asset");
  assert.deepEqual(sending.opened, [{ requestID: "id-1", assetID: "asset" }]);
  assert.equal(sending.sent.at(-1), file.size);
  assert.equal(server.bodies[0].item_id, "lesson");
  assert.equal(server.bodies[0].content_type, "video/mp4");
  assert.equal(server.completed[0].sha256_hex, await sha256OfBlob(file));
  assert.equal(server.memory.size, 0);

  const sound = new FakeServer();
  await sound.upload(mp3(PART));
  assert.equal("item_id" in sound.bodies[0], false, "the other kinds name no lesson");
});

test("the same film for another lesson is another upload", async () => {
  const server = new FakeServer();
  server.dropPart = () => true;
  const file = film(PART);
  await assert.rejects(server.film(file).done, (error: UploadError) => error.code === "INTERRUPTED");
  const target = { itemID: "other", onOpened: () => undefined };
  await assert.rejects(sendFilm(server.deps, file, target, () => undefined, new AbortController().signal));
  await assert.rejects(server.film(file).done);
  assert.equal(new Set(server.opened).size, 2);
  assert.equal(server.opened[0], server.opened[2], "and the first one goes on");
});

// SC-002, research R7: 4 GB are never sent twice because one answer was lost.
test("a lost answer to the last step sends nothing again", async () => {
  for (const [state, completions] of [["ASSEMBLED", 0], ["COMPLETING", 1]] as const) {
    const server = new FakeServer();
    const file = film(PART * 3);
    server.refuse = (_, path) => (path.endsWith("/completions") ? new Error("the connection dropped") : null);
    await assert.rejects(server.film(file).done, (error: UploadError) => error.code === "INTERRUPTED");
    server.refuse = () => null;
    server.uploadStatus = state;
    server.sentParts = [];
    const again = server.film(file);
    assert.equal(await again.done, "asset");
    assert.deepEqual(server.sentParts, [], state);
    assert.equal(server.completed.length, completions, state);
    assert.equal(server.opened[0], server.opened[1], state);
    assert.equal(server.memory.size, 0, state);
  }
  // A sound file whose answer was lost is waited for, and one that was refused is sent anew the next time.
  const sound = new FakeServer();
  sound.refuse = (_, path) => (path.endsWith("/completions") ? new Error("the connection dropped") : null);
  await assert.rejects(sound.upload(mp3(PART)));
  sound.refuse = () => null;
  sound.uploadStatus = "ASSEMBLED";
  sound.sentParts = [];
  sound.statuses = [{ status: "failed", error: "INVALID_OBJECT", retryable: false }];
  await assert.rejects(sound.upload(mp3(PART)), (error: UploadError) => error.code === "CONTENT_REFUSED");
  assert.deepEqual(sound.sentParts, []);
  assert.equal(sound.memory.size, 0);
});

test("going on with a film whose lesson has another one by now begins nothing", async () => {
  for (const status of [404, 409]) {
    const server = new FakeServer();
    server.refuse = () => problem(status, "EDIT_CONFLICT");
    const sending = server.film(film(PART), "mine");
    await assert.rejects(sending.done, (error: UploadError) => error.code === "ENDED");
    assert.deepEqual(sending.opened, []);
  }
  const ended = new FakeServer();
  ended.uploadStatus = "ABORTED";
  await assert.rejects(ended.film(film(PART), "mine").done, (error: UploadError) => error.code === "ENDED");
  assert.deepEqual(ended.opened, ["mine"]);

  // It ends in the middle too, as soon as the next address is asked for.
  const middle = new FakeServer();
  middle.refuse = (_, path) => (path.includes("/parts/") && middle.sentParts.length >= 3 ? problem(409, "UNSUPPORTED_STATE_TRANSITION") : null);
  await assert.rejects(middle.film(film(PART * 9)).done, (error: UploadError) => error.code === "ENDED");
  assert.equal(middle.completed.length, 0);

  // Whoever chooses a file anew begins anew.
  const anew = new FakeServer();
  const file = film(PART);
  anew.memory.set(`alshimy-upload:VIDEO:lesson:${file.name}:${file.size}:1`, "old");
  let first = true;
  anew.refuse = () => (first ? ((first = false), problem(409, "EDIT_CONFLICT")) : null);
  await anew.film(file).done;
  assert.deepEqual(anew.opened, ["id-1"]);

  const signedOut = new FakeServer();
  signedOut.refuse = () => problem(401, "UNAUTHENTICATED");
  await assert.rejects(signedOut.film(film(PART), "mine").done, ProblemError);
});

test("nothing here needs what iPhones before iOS 17.4 do not have", async () => {
  const any = AbortSignal.any;
  Object.assign(AbortSignal, { any: undefined });
  try {
    await new FakeServer().upload(mp3(PART * 4));
  } finally {
    Object.assign(AbortSignal, { any });
  }
});
