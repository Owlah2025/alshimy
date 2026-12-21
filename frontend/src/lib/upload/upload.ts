import { isProblem, ProblemError } from "../api/problem";
import { sha256OfBlob } from "./sha256";

/**
 * Sending one file to storage (FR-011, SC-002).
 *
 * The file goes in parts, three at a time, straight from the browser to storage. A part that drops
 * is sent again on its own; parts that arrived are never sent twice, not even after the tab was
 * closed, because storage is asked what it holds before anything is sent. When every part is there
 * the server checks the real bytes, publishes the file and reports it ready.
 */

export type FileKind = "AUDIO" | "DOCUMENT" | "IMAGE";

const MB = 1024 * 1024;

/** What each kind accepts (FR-011 to FR-013). The server decides; this only answers sooner. */
export const FILE_KINDS: Record<FileKind, { maxBytes: number; types: Record<string, string> }> = {
  AUDIO: { maxBytes: 500 * MB, types: { mp3: "audio/mpeg" } },
  DOCUMENT: { maxBytes: 50 * MB, types: { pdf: "application/pdf" } },
  IMAGE: {
    maxBytes: 5 * MB,
    types: { jpg: "image/jpeg", jpeg: "image/jpeg", png: "image/png", webp: "image/webp" },
  },
};

export function acceptOf(kind: FileKind): string {
  const { types } = FILE_KINDS[kind];
  return [...Object.keys(types).map((extension) => `.${extension}`), ...new Set(Object.values(types))].join(",");
}

export type UploadErrorCode =
  | "FILE_TYPE_NOT_ALLOWED"
  | "FILE_TOO_LARGE"
  | "FILE_EMPTY"
  /** The connection did not come back in time. Starting again continues from the parts that arrived. */
  | "INTERRUPTED"
  /** The server looked inside the file and it is not what its name says. */
  | "CONTENT_REFUSED"
  /** Preparing the file failed on the server; it may work if asked again. */
  | "PROCESSING_FAILED"
  | "REFUSED";

export class UploadError extends Error {
  constructor(
    public readonly code: UploadErrorCode,
    /** Set when the bytes are stored and only their preparation should be tried again. */
    public readonly retryAssetID?: string,
  ) {
    super(code);
    this.name = "UploadError";
  }
}

export type UploadProgress =
  | { phase: "uploading"; sentBytes: number; totalBytes: number }
  | { phase: "processing" };

export type UploadedFile = { assetID: string; durationSec: number | null };

type Part = { part_number: number; etag: string; size_bytes: number };
type Ticket = {
  asset_version_id: string;
  upload_id: string;
  storage_object_key: string;
  part_size_bytes: number;
  status: string;
  parts: Part[];
};
type Status = {
  status: "uploading" | "processing" | "ready" | "failed";
  error: string | null;
  retryable: boolean;
  duration_sec: number | null;
};

/** What the upload needs from the outside world, so its behaviour can be tested without one. */
export type UploadDeps = {
  request<T>(
    method: "GET" | "POST" | "DELETE",
    path: string,
    options?: { body?: unknown; signal?: AbortSignal },
  ): Promise<T>;
  /** Sends one part to its signed address, reporting bytes as they leave. */
  putPart(url: string, body: Blob, onSent: (bytes: number) => void, signal: AbortSignal): Promise<void>;
  sleep(ms: number, signal: AbortSignal): Promise<void>;
  /** Remembers which upload a file belongs to, so a closed tab can continue it. */
  memory: Pick<Storage, "getItem" | "setItem" | "removeItem">;
  newID(): string;
};

export const PARALLEL_PARTS = 3;
/** The waits between tries of one part: about two minutes in all before giving up. */
const RETRY_WAITS_MS = [1_000, 2_000, 4_000, 8_000, 15_000, 30_000, 60_000];
const POLL_MS = 1_000;

/** The file's type from its name, or the refusal the server would give. */
export function contentTypeOf(kind: FileKind, file: Pick<File, "name" | "size">): string {
  const { types, maxBytes } = FILE_KINDS[kind];
  const dot = file.name.lastIndexOf(".");
  const type = dot > 0 ? types[file.name.slice(dot + 1).toLowerCase()] : undefined;
  if (!type) throw new UploadError("FILE_TYPE_NOT_ALLOWED");
  if (file.size === 0) throw new UploadError("FILE_EMPTY");
  if (file.size > maxBytes) throw new UploadError("FILE_TOO_LARGE");
  return type;
}

function isRefusal(error: unknown): error is ProblemError {
  return error instanceof ProblemError && error.problem.status < 500 && error.problem.status !== 429;
}

export async function uploadFile(
  deps: UploadDeps,
  kind: FileKind,
  file: File,
  onProgress: (progress: UploadProgress) => void,
  signal: AbortSignal,
): Promise<UploadedFile> {
  const contentType = contentTypeOf(kind, file);

  /** Repeats a step while the connection is the problem; a refusal ends it at once. */
  async function persist<T>(step: () => Promise<T>): Promise<T> {
    for (let attempt = 0; ; attempt += 1) {
      signal.throwIfAborted();
      try {
        return await step();
      } catch (error) {
        signal.throwIfAborted();
        if (error instanceof UploadError || isRefusal(error)) throw error;
        if (attempt >= RETRY_WAITS_MS.length) throw new UploadError("INTERRUPTED");
        await deps.sleep(RETRY_WAITS_MS[attempt], signal);
      }
    }
  }

  const memoryKey = `alshimy-upload:${kind}:${file.name}:${file.size}:${file.lastModified}`;
  const open = (requestID: string) =>
    persist(() =>
      deps.request<Ticket>("POST", "/uploads", {
        body: { client_request_id: requestID, kind, filename: file.name.slice(-255), content_type: contentType, size: file.size },
        signal,
      }),
    );

  let ticket: Ticket | null = null;
  const remembered = deps.memory.getItem(memoryKey);
  if (remembered) {
    // An upload that ended meanwhile (expired, removed, or finished in another tab) starts over.
    ticket = await open(remembered).catch((error) => {
      if (isRefusal(error)) return null;
      throw error;
    });
    if (ticket && ticket.status !== "ACTIVE") ticket = null;
  }
  if (!ticket) {
    const requestID = deps.newID();
    try {
      ticket = await open(requestID);
    } catch (error) {
      throw refusalOf(error);
    }
    deps.memory.setItem(memoryKey, requestID);
  }

  const { asset_version_id: assetID, part_size_bytes: partSize } = ticket;
  const partCount = Math.ceil(file.size / partSize);
  const sliceOf = (number: number) => file.slice((number - 1) * partSize, number * partSize);

  // Bytes sent per part, so parallel parts add up and a part that starts over takes its bytes back.
  const sent = new Map<number, number>();
  const report = () => {
    let total = 0;
    for (const bytes of sent.values()) total += bytes;
    onProgress({ phase: "uploading", sentBytes: Math.min(total, file.size), totalBytes: file.size });
  };

  // The digest is taken while the parts travel. Its failure is raised below, where it is awaited.
  const digest = sha256OfBlob(file, signal);
  digest.catch(() => undefined);

  let stored = ticket.parts;
  const missing = () => {
    const arrived = new Set(stored.filter((p) => p.size_bytes === sliceOf(p.part_number).size).map((p) => p.part_number));
    const numbers = Array.from({ length: partCount }, (_, index) => index + 1);
    sent.clear();
    for (const number of numbers) if (arrived.has(number)) sent.set(number, sliceOf(number).size);
    return numbers.filter((number) => !arrived.has(number));
  };

  for (let round = 0; ; round += 1) {
    const queue = missing();
    report();
    if (queue.length === 0) break;
    // Storage lost a part it had acknowledged, twice over: stop rather than loop.
    if (round === 3) throw new UploadError("INTERRUPTED");
    const stop = new AbortController();
    const partSignal = AbortSignal.any([signal, stop.signal]);
    const worker = async () => {
      for (let number = queue.shift(); number !== undefined; number = queue.shift()) {
        const part = number;
        await persist(async () => {
          partSignal.throwIfAborted();
          sent.set(part, 0);
          report();
          // A fresh address each time: a signed one expires while a connection is down.
          const { url } = await deps.request<{ url: string }>("POST", `/uploads/${assetID}/multipart/parts/${part}`, {
            signal: partSignal,
          });
          await deps.putPart(
            url,
            sliceOf(part),
            (bytes) => {
              sent.set(part, bytes);
              report();
            },
            partSignal,
          );
          sent.set(part, sliceOf(part).size);
          report();
        });
      }
    };
    const results = await Promise.allSettled(
      Array.from({ length: Math.min(PARALLEL_PARTS, queue.length) }, () =>
        worker().catch((error) => {
          stop.abort(error);
          throw error;
        }),
      ),
    );
    signal.throwIfAborted();
    const failure = results.find((result) => result.status === "rejected");
    if (failure) throw refusalOf((failure as PromiseRejectedResult).reason);
    stored = (await persist(() => deps.request<Ticket>("GET", `/uploads/${assetID}/multipart`, { signal }))).parts;
  }

  onProgress({ phase: "processing" });
  const sha256 = await digest;
  const eventID = deps.newID();
  try {
    await persist(() =>
      deps.request("POST", `/uploads/${assetID}/multipart/completions`, {
        body: {
          upload_id: ticket.upload_id,
          provider_event_id: eventID,
          storage_object_key: ticket.storage_object_key,
          content_type: contentType,
          size_bytes: file.size,
          sha256_hex: sha256,
          parts: stored
            .map((part) => ({ part_number: part.part_number, etag: part.etag }))
            .sort((a, b) => a.part_number - b.part_number),
        },
        signal,
      }),
    );
  } catch (error) {
    if (isRefusal(error)) deps.memory.removeItem(memoryKey);
    throw refusalOf(error);
  }
  deps.memory.removeItem(memoryKey);
  return waitUntilReady(deps, assetID, signal);
}

/** Asks how the file is doing until the server has published it or refused it. */
export async function waitUntilReady(deps: UploadDeps, assetID: string, signal: AbortSignal): Promise<UploadedFile> {
  for (let misses = 0; ; ) {
    signal.throwIfAborted();
    try {
      const status = await deps.request<Status>("GET", `/uploads/${assetID}`, { signal });
      misses = 0;
      if (status.status === "ready") return { assetID, durationSec: status.duration_sec };
      if (status.status === "failed") {
        throw status.retryable ? new UploadError("PROCESSING_FAILED", assetID) : new UploadError("CONTENT_REFUSED");
      }
    } catch (error) {
      signal.throwIfAborted();
      if (error instanceof UploadError) throw error;
      misses += 1;
      if (isRefusal(error)) throw refusalOf(error);
      // The bytes are safe on the server, so only the preparation is asked about again.
      if (misses > 60) throw new UploadError("PROCESSING_FAILED", assetID);
    }
    await deps.sleep(POLL_MS, signal);
  }
}

/** Asks the server to prepare a stored file again, then waits for it. */
export async function retryProcessing(deps: UploadDeps, assetID: string, signal: AbortSignal): Promise<UploadedFile> {
  try {
    await deps.request("POST", `/uploads/${assetID}/retry`, { signal });
  } catch (error) {
    // A file that recovered on its own refuses the retry; its status says so.
    if (!(error instanceof ProblemError) || error.problem.status !== 409) {
      signal.throwIfAborted();
      throw isRefusal(error) ? refusalOf(error) : new UploadError("PROCESSING_FAILED", assetID);
    }
  }
  return waitUntilReady(deps, assetID, signal);
}

function refusalOf(error: unknown): unknown {
  if (!(error instanceof ProblemError) || !isProblem(error.problem)) return error;
  const code = error.problem.errors?.[0]?.code;
  if (code === "FILE_TOO_LARGE" || code === "FILE_TYPE_NOT_ALLOWED") return new UploadError(code);
  if (code === "CONTENT_TYPE_MISMATCH" || code === "VIDEO_CONTENT_TYPE_MISMATCH") return new UploadError("CONTENT_REFUSED");
  // A lapsed session or a removed admin is the caller's to explain, not the file's.
  return error.problem.status === 401 || error.problem.status === 403 ? error : new UploadError("REFUSED");
}
