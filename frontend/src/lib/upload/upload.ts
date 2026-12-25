import { isProblem, ProblemError } from "../api/problem";

/**
 * Sending one file to storage (FR-011, SC-002).
 *
 * The file goes in parts, three at a time, straight from the browser to storage. A part that drops
 * is sent again on its own; parts that arrived are never sent twice, not even after the tab was
 * closed, because storage is asked what it holds before anything is sent. When every part is there
 * the server checks the real bytes, publishes the file and reports it ready.
 *
 * A film goes the same way (spec 005), except that it belongs to a lesson from the start and that
 * nobody waits here for its preparing, which takes hours.
 */

/** The files that a form attaches when it is saved. `VOICE` is a recorded answer (spec 006). */
export type AttachedKind = "AUDIO" | "DOCUMENT" | "IMAGE" | "VOICE";
export type FileKind = AttachedKind | "VIDEO";

const MB = 1024 * 1024;

/** What each kind accepts (FR-011 to FR-013). The server decides; this only answers sooner. */
export const FILE_KINDS: Record<FileKind, { maxBytes: number; types: Record<string, string> }> = {
  AUDIO: { maxBytes: 500 * MB, types: { mp3: "audio/mpeg" } },
  DOCUMENT: { maxBytes: 50 * MB, types: { pdf: "application/pdf" } },
  IMAGE: {
    maxBytes: 5 * MB,
    types: { jpg: "image/jpeg", jpeg: "image/jpeg", png: "image/png", webp: "image/webp" },
  },
  VIDEO: { maxBytes: 4096 * MB, types: { mp4: "video/mp4", m4v: "video/mp4", mov: "video/quicktime" } },
  VOICE: {
    maxBytes: 30 * MB,
    types: { mp3: "audio/mpeg", m4a: "audio/mp4", ogg: "audio/ogg", oga: "audio/ogg", opus: "audio/ogg", webm: "audio/webm" },
  },
};

/** What browsers call the file of a voice memo. */
const VOICE_MEMO = "audio/x-m4a";

export function acceptOf(kind: FileKind): string {
  const { types } = FILE_KINDS[kind];
  const named = [...new Set(Object.values(types)), ...(kind === "VOICE" ? [VOICE_MEMO] : [])];
  return [...Object.keys(types).map((extension) => `.${extension}`), ...named].join(",");
}

export type UploadErrorCode =
  | "FILE_TYPE_NOT_ALLOWED"
  | "FILE_TOO_LARGE"
  | "FILE_EMPTY"
  | "FILM_TOO_LARGE"
  /** Its first bytes are not those of an MP4 or MOV, whatever its name says. */
  | "NOT_A_VIDEO"
  /** The connection did not come back in time. Starting again continues from the parts that arrived. */
  | "INTERRUPTED"
  /** The server looked inside the file and it is not what its name says. */
  | "CONTENT_REFUSED"
  /** Preparing the file failed on the server; it may work if asked again. */
  | "PROCESSING_FAILED"
  /** The lesson no longer waits for this film: somebody removed it or sent another one. */
  | "ENDED"
  | VoiceFault
  | "REFUSED";

const voiceFaults = ["VOICE_FORMAT", "VOICE_TOO_LONG", "VOICE_SILENT"] as const;
/** What the server says about a recording that it does not take (FR-020 of spec 006). */
type VoiceFault = (typeof voiceFaults)[number];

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
  /** Runs something later, unless the function it returns is called first. */
  after(ms: number, run: () => void): () => void;
  /** The file's SHA-256. A film's is taken in a thread of its own. */
  digest(file: Blob, signal: AbortSignal): Promise<string>;
  /** Remembers which upload a file belongs to, so a closed tab can continue it. */
  memory: Pick<Storage, "getItem" | "setItem" | "removeItem">;
  newID(): string;
};

export const PARALLEL_PARTS = 3;
/** The waits between tries of one part: about two minutes in all before giving up. */
const RETRY_WAITS_MS = [1_000, 2_000, 4_000, 8_000, 15_000, 30_000, 60_000];
const POLL_MS = 1_000;
/**
 * A part is given up when nothing of it moved for this long. There is no limit for the whole part:
 * on a slow line 8 MB take minutes, and a limit would send them again and again without an end.
 */
export const STALL_MS = 60_000;

/** The type of a recording that some program gave a name without an ending: `audio/webm;codecs=opus`. */
function voiceTypeOf(said: string): string | undefined {
  const type = said.split(";", 1)[0].trim().toLowerCase();
  return type === VOICE_MEMO ? "audio/mp4" : Object.values(FILE_KINDS.VOICE.types).find((known) => known === type);
}

/** The file's type from its name, or the refusal the server would give. */
export function contentTypeOf(kind: FileKind, file: Pick<File, "name" | "size"> & { type?: string }): string {
  const { types, maxBytes } = FILE_KINDS[kind];
  const dot = file.name.lastIndexOf(".");
  const type = (dot > 0 ? types[file.name.slice(dot + 1).toLowerCase()] : undefined) ?? (kind === "VOICE" ? voiceTypeOf(file.type ?? "") : undefined);
  if (!type) throw new UploadError("FILE_TYPE_NOT_ALLOWED");
  if (file.size === 0) throw new UploadError("FILE_EMPTY");
  if (file.size > maxBytes) throw new UploadError(kind === "VIDEO" ? "FILM_TOO_LARGE" : "FILE_TOO_LARGE");
  return type;
}

/** The brands the server takes for a film (`media/format.go`). */
const FILM_BRANDS = new Set(["isom", "iso2", "iso4", "iso5", "iso6", "avc1", "mp41", "mp42", "dash", "qt  ", "M4V "]);

/** Refuses a file that is no film before hours are spent on sending it. The server looks again. */
export async function checkFilm(file: Pick<File, "name" | "size" | "slice">): Promise<string> {
  const type = contentTypeOf("VIDEO", file);
  const start = new Uint8Array(await file.slice(0, 16).arrayBuffer());
  const text = (from: number, to: number) => String.fromCharCode(...start.slice(from, to));
  if (start.length < 16 || text(4, 8) !== "ftyp" || !FILM_BRANDS.has(text(8, 12))) throw new UploadError("NOT_A_VIDEO");
  return type;
}

/**
 * A signal that ends with the first of these, and the way to let go of them. iPhones before iOS 17.4
 * have no `AbortSignal.any`.
 */
function firstOf(...signals: AbortSignal[]): { signal: AbortSignal; release: () => void } {
  const both = new AbortController();
  const undo = signals.map((signal) => {
    const end = () => both.abort(signal.reason);
    if (signal.aborted) end();
    else signal.addEventListener("abort", end);
    return () => signal.removeEventListener("abort", end);
  });
  return { signal: both.signal, release: () => undo.forEach((step) => step()) };
}

/** Sends one part, and gives it up when it stops moving. */
async function putMoving(deps: UploadDeps, url: string, body: Blob, onSent: (bytes: number) => void, signal: AbortSignal) {
  const stalled = new AbortController();
  const either = firstOf(signal, stalled.signal);
  const giveUp = () => stalled.abort(new Error("the connection stalled"));
  let cancel = deps.after(STALL_MS, giveUp);
  let moved = 0;
  try {
    await deps.putPart(
      url,
      body,
      (bytes) => {
        if (bytes > moved) {
          moved = bytes;
          cancel();
          cancel = deps.after(STALL_MS, giveUp);
        }
        onSent(bytes);
      },
      either.signal,
    );
  } finally {
    cancel();
    either.release();
  }
}

function isRefusal(error: unknown): error is ProblemError {
  return error instanceof ProblemError && error.problem.status < 500 && error.problem.status !== 429;
}

export async function uploadFile(
  deps: UploadDeps,
  kind: AttachedKind,
  file: File,
  onProgress: (progress: UploadProgress) => void,
  signal: AbortSignal,
): Promise<UploadedFile> {
  const memoryKey = `alshimy-upload:${kind}:${file.name}:${file.size}:${file.lastModified}`;
  const { assetID, sentNow } = await sendFile(deps, { kind, file, contentType: contentTypeOf(kind, file), memoryKey }, onProgress, signal);
  try {
    return await waitUntilReady(deps, assetID, signal);
  } catch (error) {
    // The file arrived in an earlier try whose answer was lost, and was refused: it is sent anew.
    if (!sentNow && error instanceof UploadError && error.code === "CONTENT_REFUSED") deps.memory.removeItem(memoryKey);
    throw error;
  }
}

/** Where a film goes, and how an upload that has begun goes on. */
export type FilmTarget = {
  itemID: string;
  /** The upload to go on with. When it has ended, nothing else is begun in its place. */
  requestID?: string;
  onOpened: (upload: { requestID: string; assetID: string }) => void;
};

/** Sends a film and ends when the server has it all; the lesson shows how its preparing goes on. */
export async function sendFilm(
  deps: UploadDeps,
  file: File,
  target: FilmTarget,
  onSent: (sentBytes: number) => void,
  signal: AbortSignal,
): Promise<string> {
  const contentType = await checkFilm(file);
  const memoryKey = `alshimy-upload:VIDEO:${target.itemID}:${file.name}:${file.size}:${file.lastModified}`;
  const job = { kind: "VIDEO" as const, file, contentType, memoryKey, target };
  const { assetID } = await sendFile(deps, job, (step) => (step.phase === "uploading" ? onSent(step.sentBytes) : undefined), signal);
  return assetID;
}

type SendJob = { kind: FileKind; file: File; contentType: string; memoryKey: string; target?: FilmTarget };

/** Sends what is missing of a file and takes the last step. `sentNow` is false when it had all arrived before. */
async function sendFile(
  deps: UploadDeps,
  { kind, file, contentType, memoryKey, target }: SendJob,
  onProgress: (progress: UploadProgress) => void,
  signal: AbortSignal,
): Promise<{ assetID: string; sentNow: boolean }> {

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

  const refused = (error: unknown) => (target ? filmRefusalOf(error) : refusalOf(error));
  const open = (requestID: string) =>
    persist(() =>
      deps.request<Ticket>("POST", "/uploads", {
        body: {
          client_request_id: requestID,
          kind,
          ...(target ? { item_id: target.itemID } : {}),
          filename: file.name.slice(-255),
          content_type: contentType,
          size: file.size,
        },
        signal,
      }),
    );

  let ticket: Ticket | null = null;
  let requestID = target?.requestID ?? deps.memory.getItem(memoryKey);
  if (requestID) {
    try {
      ticket = await open(requestID);
      // COMPLETING and ASSEMBLED: every byte is there, and the answer to the last step was lost.
      if (!["ACTIVE", "COMPLETING", "ASSEMBLED"].includes(ticket.status)) ticket = null;
    } catch (error) {
      if (!isRefusal(error) || error.problem.status === 401 || target?.requestID) throw refused(error);
    }
    if (!ticket && target?.requestID) throw new UploadError("ENDED");
  }
  // An upload that ended meanwhile (expired, removed, or finished in another tab) starts over.
  if (!ticket || !requestID) {
    requestID = deps.newID();
    try {
      ticket = await open(requestID);
    } catch (error) {
      throw refused(error);
    }
    deps.memory.setItem(memoryKey, requestID);
  }

  const { asset_version_id: assetID, part_size_bytes: partSize } = ticket;
  target?.onOpened({ requestID, assetID });
  if (ticket.status === "ASSEMBLED") {
    if (target) deps.memory.removeItem(memoryKey);
    return { assetID, sentNow: false };
  }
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
  const digest = deps.digest(file, signal);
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
    const { signal: partSignal, release } = firstOf(signal, stop.signal);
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
          await putMoving(
            deps,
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
    release();
    signal.throwIfAborted();
    const failure = results.find((result) => result.status === "rejected");
    if (failure) throw refused((failure as PromiseRejectedResult).reason);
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
    throw refused(error);
  }
  deps.memory.removeItem(memoryKey);
  return { assetID, sentNow: true };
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
        const fault = voiceFaults.find((known) => known === status.error);
        if (fault) throw new UploadError(fault);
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

/** A film whose lesson waits for another one, or for none, is over; it is not a bad file. */
function filmRefusalOf(error: unknown): unknown {
  if (error instanceof ProblemError && [404, 409].includes(error.problem.status)) return new UploadError("ENDED");
  return refusalOf(error);
}

function refusalOf(error: unknown): unknown {
  if (!(error instanceof ProblemError) || !isProblem(error.problem)) return error;
  const code = error.problem.errors?.[0]?.code;
  if (code === "FILE_TOO_LARGE" || code === "FILE_TYPE_NOT_ALLOWED") return new UploadError(code);
  if (code === "CONTENT_TYPE_MISMATCH" || code === "VIDEO_CONTENT_TYPE_MISMATCH") return new UploadError("CONTENT_REFUSED");
  // A lapsed session or a removed admin is the caller's to explain, not the file's.
  return error.problem.status === 401 || error.problem.status === 403 ? error : new UploadError("REFUSED");
}
