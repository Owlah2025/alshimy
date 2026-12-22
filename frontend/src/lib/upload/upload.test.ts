import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import test from "node:test";

import { ProblemError } from "../api/problem";
import { sha256OfBlob } from "./sha256";
import {
  contentTypeOf,
  PARALLEL_PARTS,
  retryProcessing,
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
    putPart: async (url, body, onSent) => {
      const number = Number(url.split("/").pop());
      this.sentParts.push(number);
      this.inFlight += 1;
      this.mostInFlight = Math.max(this.mostInFlight, this.inFlight);
      try {
        const bytes = new Uint8Array(await body.arrayBuffer());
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
    memory: {
      getItem: (key) => this.memory.get(key) ?? null,
      setItem: (key, value) => void this.memory.set(key, value),
      removeItem: (key) => void this.memory.delete(key),
    },
    newID: () => `id-${(this.ids += 1)}`,
  };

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
