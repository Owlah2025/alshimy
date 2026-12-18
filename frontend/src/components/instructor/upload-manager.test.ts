import assert from "node:assert/strict";
import { test } from "node:test";

import type { MultipartCompletionResult, ResumableInput } from "../../lib/api/media-multipart";
import {
  UploadManager,
  canDismiss,
  canRetry,
  lessonsHoldingUploads,
  summarizeUploads,
  type UploadManagerDependencies,
} from "./upload-manager";

type Deferred<T> = { promise: Promise<T>; resolve: (value: T) => void; reject: (error: unknown) => void };
function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

const flush = () => new Promise((resolve) => setImmediate(resolve));

const completion = (lessonID: string): MultipartCompletionResult => ({
  state: "QUARANTINED",
  duplicate: false,
  asset_version_id: `asset-${lessonID}`,
  storage_object_key: "key",
  storage_object_version: "v",
  sha256_hex: `sha-${lessonID}`,
  provider_event_id: "event",
});

class PauseError extends Error {}
class PermanentError extends Error {}

function harness(overrides: Partial<UploadManagerDependencies> = {}, pollTimeoutMs = 60_000) {
  const uploads = new Map<string, Deferred<MultipartCompletionResult>>();
  const calls = { upload: [] as ResumableInput[], attach: [] as string[], acknowledged: [] as string[], cancelled: [] as string[], changed: 0 };
  const statuses = new Map<string, string[]>();
  const deps: UploadManagerDependencies = {
    upload: (_file, input, onProgress) => {
      calls.upload.push(input);
      onProgress(0.5);
      const pending = deferred<MultipartCompletionResult>();
      uploads.set(input.lessonID!, pending);
      input.drain?.addEventListener("abort", () => pending.reject(new PauseError("paused")));
      input.signal?.addEventListener("abort", () => pending.reject(new DOMException("aborted", "AbortError")));
      return pending.promise;
    },
    attach: async (job) => {
      calls.attach.push(job.lessonID);
      return { selected: true };
    },
    acknowledge: (_input, digest) => calls.acknowledged.push(digest),
    cancelSaved: async (input) => {
      calls.cancelled.push(input.storageKeyId);
    },
    status: async (assetVersionID) => {
      const queue = statuses.get(assetVersionID) ?? ["READY"];
      const state = queue.length > 1 ? queue.shift()! : queue[0];
      return { state } as never;
    },
    isReady: (state) => state === "READY",
    isTerminal: (state) => state === "FAILED" || state === "REJECTED",
    csrf: () => "csrf",
    isPause: (error) => error instanceof PauseError,
    isPermanentStatusError: (error) => error instanceof PermanentError,
    describeError: (error) => String((error as Error).message),
    wait: async () => undefined,
    onCourseChanged: () => {
      calls.changed += 1;
    },
    locale: () => "en",
    messages: { csrfMissing: "csrf missing", superseded: "superseded", processingTimeout: "still processing", processingFailed: (state) => `failed ${state}` },
    ...overrides,
  };
  const manager = new UploadManager(deps, { concurrency: 2, pollMs: 0, pollTimeoutMs });
  return { manager, uploads, calls, statuses };
}

const file = (name: string) => ({ name, size: 10, type: "video/mp4" }) as unknown as File;
const request = (lessonID: string) => ({ courseID: "c1", revisionID: "r1", lessonID, lessonTitle: lessonID, file: file(`${lessonID}.mp4`) });

test("jobs upload under the lesson's own checkpoint key, at most two at a time", async () => {
  const { manager, uploads, calls } = harness();
  manager.enqueue([request("l1"), request("l2"), request("l3")]);
  await flush();
  assert.deepEqual(calls.upload.map((input) => input.storageKeyId), ["video-l1", "video-l2"]);
  assert.equal(calls.upload[0].kind, "VIDEO");
  assert.deepEqual(manager.snapshot().map((job) => job.state), ["UPLOADING", "UPLOADING", "QUEUED"]);
  assert.equal(manager.snapshot()[0].uploadFraction, 0.5);

  uploads.get("l1")!.resolve(completion("l1"));
  await flush();
  await flush();
  // The finished upload is attached, acknowledged, watched to READY, and the next one started.
  assert.deepEqual(calls.attach, ["l1"]);
  assert.deepEqual(calls.acknowledged, ["sha-l1"]);
  assert.equal(manager.snapshot()[0].state, "READY");
  assert.deepEqual(calls.upload.map((input) => input.storageKeyId), ["video-l1", "video-l2", "video-l3"]);
  assert.ok(calls.changed >= 2);
});

test("uploading and processing are separate, and a failed processing run is reported", async () => {
  const { manager, uploads, statuses } = harness();
  statuses.set("asset-l1", ["PROCESSING", "PROCESSING", "FAILED"]);
  manager.enqueue([request("l1")]);
  await flush();
  uploads.get("l1")!.resolve(completion("l1"));
  for (let index = 0; index < 6; index += 1) await flush();
  const [job] = manager.snapshot();
  assert.equal(job.state, "FAILED");
  assert.equal(job.message, "failed FAILED");
  assert.equal(job.uploadFraction, 1);
});

test("a pause saves the job for resume, and resume continues it", async () => {
  const { manager, uploads, calls } = harness();
  const [id] = manager.enqueue([request("l1")]);
  await flush();
  manager.pause(id);
  await flush();
  assert.equal(manager.snapshot()[0].state, "PAUSED");
  assert.equal(summarizeUploads(manager.snapshot()).attention, 1);

  manager.resume(id);
  await flush();
  assert.equal(manager.snapshot()[0].state, "UPLOADING");
  assert.equal(calls.upload.length, 2, "resume reruns the same resumable upload");
  uploads.get("l1")!.resolve(completion("l1"));
  for (let index = 0; index < 4; index += 1) await flush();
  assert.equal(manager.snapshot()[0].state, "READY");
});

test("an upload error fails the job without selecting anything; retry is a resume", async () => {
  const { manager, uploads, calls } = harness();
  const [id] = manager.enqueue([request("l1")]);
  await flush();
  uploads.get("l1")!.reject(new Error("connection dropped"));
  await flush();
  assert.equal(manager.snapshot()[0].state, "FAILED");
  assert.equal(manager.snapshot()[0].message, "connection dropped");
  assert.deepEqual(calls.attach, [], "a failed upload must never select a video");
  manager.resume(id);
  await flush();
  assert.equal(manager.snapshot()[0].state, "UPLOADING");
});

test("cancel discards saved parts and never selects; a queued job is simply removed", async () => {
  const { manager, calls } = harness();
  const [first, , third] = manager.enqueue([request("l1"), request("l2"), request("l3")]);
  await flush();
  await manager.cancel(third);
  assert.deepEqual(calls.cancelled, [], "a job that never started has nothing saved");
  await manager.cancel(first);
  assert.deepEqual(calls.cancelled, ["video-l1"]);
  assert.deepEqual(calls.attach, []);
  assert.deepEqual(manager.snapshot().map((job) => job.lessonID), ["l2"]);
});

test("a video superseded by another selection is reported, and nothing is assumed", async () => {
  const { manager, uploads } = harness({ attach: async () => ({ selected: false }) });
  manager.enqueue([request("l1")]);
  await flush();
  uploads.get("l1")!.resolve(completion("l1"));
  for (let index = 0; index < 4; index += 1) await flush();
  assert.equal(manager.snapshot()[0].state, "SUPERSEDED");
  manager.clearFinished();
  assert.equal(manager.snapshot().length, 0);
});

test("without a CSRF token nothing is sent", async () => {
  const { manager, calls } = harness({ csrf: () => null });
  manager.enqueue([request("l1")]);
  await flush();
  assert.equal(manager.snapshot()[0].state, "FAILED");
  assert.equal(calls.upload.length, 0);
});

const settle = async (times = 6) => {
  for (let index = 0; index < times; index += 1) await flush();
};

test("an attach failure keeps the bytes; Retry completes and attaches again", async () => {
  let attempts = 0;
  const { manager, uploads, calls } = harness({
    attach: async (job) => {
      attempts += 1;
      calls.attach.push(job.lessonID);
      if (attempts === 1) throw new Error("attach refused");
      return { selected: true };
    },
  });
  const [id] = manager.enqueue([request("l1")]);
  await flush();
  uploads.get("l1")!.resolve(completion("l1"));
  await settle();
  const [failed] = manager.snapshot();
  assert.equal(failed.state, "FAILED");
  assert.equal(failed.failedAt, "ATTACH");
  assert.deepEqual(calls.acknowledged, [], "nothing is acknowledged before an attach succeeds");
  assert.ok(canRetry(failed));

  manager.resume(id);
  await flush();
  uploads.get("l1")!.resolve(completion("l1"));
  await settle();
  assert.equal(manager.snapshot()[0].state, "READY");
  assert.deepEqual(calls.acknowledged, ["sha-l1"]);
});

test("a processing failure cannot be retried from the queue, but can be dismissed", async () => {
  const { manager, uploads, statuses } = harness();
  statuses.set("asset-l1", ["FAILED"]);
  const [id] = manager.enqueue([request("l1")]);
  await flush();
  uploads.get("l1")!.resolve(completion("l1"));
  await settle();
  const [job] = manager.snapshot();
  assert.equal(job.failedAt, "PROCESSING");
  assert.equal(canRetry(job), false);
  assert.ok(canDismiss(job));
  manager.resume(id);
  assert.equal(manager.snapshot()[0].state, "FAILED");
  manager.dismiss(id);
  assert.equal(manager.snapshot().length, 0);
});

test("a lesson already in the queue is not queued twice, and Smart Matching is told", async () => {
  const { manager, calls } = harness();
  manager.enqueue([request("l1")]);
  await flush();
  const second = manager.enqueue([request("l1"), request("l2")]);
  assert.equal(second.length, 1);
  assert.deepEqual(manager.snapshot().map((job) => job.lessonID), ["l1", "l2"]);
  assert.deepEqual([...lessonsHoldingUploads(manager.snapshot())].sort(), ["l1", "l2"]);
  await flush();
  assert.equal(calls.upload.filter((input) => input.lessonID === "l1").length, 1);
});

test("what enqueue leaves out is reported, so Smart Matching never counts it as started", async () => {
  const { manager } = harness();
  manager.enqueue([request("l1")]);
  await flush();
  const skipped = manager.alreadyHolding([request("l1"), request("l2")]);
  assert.deepEqual(skipped.map((entry) => entry.lessonID), ["l1"]);
  assert.equal(manager.enqueue([request("l1"), request("l2")]).length, 2 - skipped.length);
});

test("a finished row is replaced when the same lesson is queued again", async () => {
  const { manager, uploads } = harness();
  manager.enqueue([request("l1")]);
  await flush();
  uploads.get("l1")!.resolve(completion("l1"));
  await settle();
  assert.equal(manager.snapshot()[0].state, "READY");
  assert.equal(lessonsHoldingUploads(manager.snapshot()).size, 0);
  const [replacement] = manager.enqueue([request("l1")]);
  assert.equal(manager.snapshot().length, 1, "one row per lesson");
  assert.equal(manager.snapshot()[0].id, replacement);
});

test("cancelling a running upload waits for it to stop before discarding its saved parts", async () => {
  const order: string[] = [];
  const { manager, calls } = harness({
    cancelSaved: async (input) => {
      order.push("cancelSaved");
      calls.cancelled.push(input.storageKeyId);
    },
  });
  const [id] = manager.enqueue([request("l1")]);
  await flush();
  const cancelled = manager.cancel(id).then(() => order.push("cancel resolved"));
  order.push("cancel called");
  await cancelled;
  assert.deepEqual(order, ["cancel called", "cancelSaved", "cancel resolved"]);
  assert.deepEqual(calls.attach, []);
});

test("a paused job that was resumed and is waiting still has its saved parts discarded on cancel", async () => {
  const { manager, calls } = harness();
  const ids = manager.enqueue([request("l1"), request("l2"), request("l3")]);
  await flush();
  manager.pause(ids[0]);
  await flush();
  manager.resume(ids[0]); // back to QUEUED behind l3, which took its slot
  assert.equal(manager.snapshot().find((job) => job.id === ids[0])!.state, "QUEUED");
  await manager.cancel(ids[0]);
  assert.deepEqual(calls.cancelled, ["video-l1"]);
});

test("a failing cancel does not break the queue", async () => {
  const { manager, calls } = harness({
    cancelSaved: async () => {
      throw new Error("offline");
    },
  });
  const ids = manager.enqueue([request("l1"), request("l2"), request("l3")]);
  await flush();
  await manager.cancel(ids[0]);
  await flush();
  assert.deepEqual(calls.upload.map((input) => input.lessonID), ["l1", "l2", "l3"], "the next job still starts");
});

test("bookkeeping after a successful attach never fails the job", async () => {
  const { manager, uploads } = harness({
    acknowledge: () => {
      throw new Error("storage full");
    },
    onCourseChanged: () => {
      throw new Error("listener broke");
    },
  });
  manager.enqueue([request("l1")]);
  await flush();
  uploads.get("l1")!.resolve(completion("l1"));
  await settle();
  assert.equal(manager.snapshot()[0].state, "READY");
});

test("watching stops on a permanent status error and at the deadline, with a message", async () => {
  const permanent = harness({
    status: async () => {
      throw new PermanentError("not found");
    },
  });
  permanent.manager.enqueue([request("l1")]);
  await flush();
  permanent.uploads.get("l1")!.resolve(completion("l1"));
  await settle();
  assert.equal(permanent.manager.snapshot()[0].state, "FAILED");
  assert.equal(permanent.manager.snapshot()[0].message, "not found");

  const slow = harness({}, -1);
  slow.statuses.set("asset-l1", ["PROCESSING"]);
  slow.manager.enqueue([request("l1")]);
  await flush();
  slow.uploads.get("l1")!.resolve(completion("l1"));
  await settle();
  assert.equal(slow.manager.snapshot()[0].state, "FAILED");
  assert.equal(slow.manager.snapshot()[0].message, "still processing");
});

test("dispose stops every transfer and selects nothing", async () => {
  const { manager, calls } = harness();
  manager.enqueue([request("l1"), request("l2")]);
  await flush();
  manager.dispose();
  await settle();
  assert.equal(manager.snapshot().length, 0);
  assert.deepEqual(calls.attach, []);
});
