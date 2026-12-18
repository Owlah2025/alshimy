import type { MultipartCompletionResult, ResumableInput } from "../../lib/api/media-multipart";
import { processingProgressOf, type MediaAssetStatus } from "../../lib/api/media-upload";

/**
 * The Instructor's upload manager (D-119 items 12 and 13): the queue that Smart Matching hands its
 * confirmed batch to, visible across the instructor workspace.
 *
 * It is the lesson video control's own pipeline run for many files: the same resumable multipart
 * upload under the same per-Lesson checkpoint key, the same complete-and-select request, the same
 * processing status. So a paused or interrupted job is resumed from its saved parts, a reload is
 * recovered from the Lesson's own control (the browser drops File handles, so the Instructor
 * re-selects the same file there), and the per-control lock refuses two uploads to one Lesson.
 *
 * Uploading and processing are separate states. A job's video is selected in the course draft
 * only after its bytes are complete and verified, so a failed, paused or cancelled job never
 * blanks the Lesson: it keeps whatever video it had, and the live course keeps its own until the
 * Instructor publishes.
 */
export type UploadJobState =
  | "QUEUED"
  | "UPLOADING"
  | "ATTACHING"
  | "PROCESSING"
  | "READY"
  | "PAUSED"
  | "FAILED"
  | "SUPERSEDED";

export type UploadJob = {
  id: string;
  courseID: string;
  revisionID: string;
  lessonID: string;
  lessonTitle: string;
  fileName: string;
  sizeBytes: number;
  state: UploadJobState;
  /** 0..1 of the bytes stored, during UPLOADING and after it. */
  uploadFraction: number;
  /** 0..100 once processing reports it. */
  processingPercent: number | null;
  message: string | null;
  /** Where a FAILED job stopped: an upload or attach can be retried; a processing failure cannot. */
  failedAt: "UPLOAD" | "ATTACH" | "PROCESSING" | null;
  /** Whether a run began, so a checkpoint or server session may exist for it. */
  started: boolean;
};

export type UploadRequest = {
  courseID: string;
  revisionID: string;
  lessonID: string;
  lessonTitle: string;
  file: File;
};

export type UploadManagerDependencies = {
  upload: (file: File, input: ResumableInput, onProgress: (fraction: number) => void) => Promise<MultipartCompletionResult>;
  attach: (job: UploadJob, file: File, completion: MultipartCompletionResult, csrf: string) => Promise<{ selected: boolean }>;
  acknowledge: (input: ResumableInput, digest: string) => void;
  cancelSaved: (input: ResumableInput) => Promise<void>;
  status: (assetVersionID: string) => Promise<MediaAssetStatus>;
  isReady: (state: string) => boolean;
  isTerminal: (state: string) => boolean;
  csrf: () => string | null;
  isPause: (error: unknown) => boolean;
  /** A status read that will never succeed (4xx other than 429): stop watching. */
  isPermanentStatusError: (error: unknown) => boolean;
  describeError: (error: unknown) => string;
  wait: (ms: number) => Promise<void>;
  /** The course changed on the server (a video was selected or finished processing). */
  onCourseChanged: (courseID: string) => void;
  locale: () => "ar" | "en";
  messages: { csrfMissing: string; superseded: string; processingTimeout: string; processingFailed: (state: string) => string };
};

const ACTIVE: readonly UploadJobState[] = ["QUEUED", "UPLOADING", "ATTACHING", "PROCESSING"];

/** Counts for the workspace indicator: what is still moving and what needs the Instructor. */
export function summarizeUploads(jobs: readonly UploadJob[]) {
  return {
    active: jobs.filter((job) => ACTIVE.includes(job.state)).length,
    uploading: jobs.filter((job) => job.state === "QUEUED" || job.state === "UPLOADING" || job.state === "ATTACHING").length,
    processing: jobs.filter((job) => job.state === "PROCESSING").length,
    ready: jobs.filter((job) => job.state === "READY").length,
    attention: jobs.filter((job) => job.state === "FAILED" || job.state === "PAUSED").length,
  };
}

/** A job that holds this Lesson's upload checkpoint and lock; a second upload must wait for it. */
function holdsUpload(job: UploadJob): boolean {
  return (
    job.state === "QUEUED" ||
    job.state === "UPLOADING" ||
    job.state === "ATTACHING" ||
    job.state === "PAUSED" ||
    (job.state === "FAILED" && job.failedAt !== "PROCESSING")
  );
}

/** Lessons whose video is already in the queue, so Smart Matching can refuse a second file. */
export function lessonsHoldingUploads(jobs: readonly UploadJob[]): Set<string> {
  return new Set(jobs.filter(holdsUpload).map((job) => job.lessonID));
}

export function canRetry(job: UploadJob): boolean {
  return job.state === "PAUSED" || (job.state === "FAILED" && job.failedAt !== "PROCESSING");
}

export function canCancel(job: UploadJob): boolean {
  return job.state === "QUEUED" || job.state === "UPLOADING" || job.state === "PAUSED" || (job.state === "FAILED" && job.failedAt !== "PROCESSING");
}

export function canDismiss(job: UploadJob): boolean {
  return job.state === "READY" || job.state === "SUPERSEDED" || job.state === "FAILED";
}

type Running = { file: File; abort: AbortController; drain: AbortController; settled: Promise<void> };

export class UploadManager {
  private jobs: UploadJob[] = [];
  private files = new Map<string, File>();
  private running = new Map<string, Running>();
  private listeners = new Set<(jobs: UploadJob[]) => void>();
  private sequence = 0;

  constructor(
    private readonly deps: UploadManagerDependencies,
    private readonly options: { concurrency: number; pollMs: number; pollTimeoutMs: number } = {
      concurrency: 2,
      pollMs: 2000,
      pollTimeoutMs: 30 * 60 * 1000,
    },
  ) {}

  subscribe(listener: (jobs: UploadJob[]) => void): () => void {
    this.listeners.add(listener);
    listener(this.snapshot());
    return () => this.listeners.delete(listener);
  }

  snapshot(): UploadJob[] {
    return this.jobs.map((job) => ({ ...job }));
  }

  /**
   * Queues uploads. A Lesson that already holds an upload in the queue is skipped: its checkpoint
   * and lock belong to that job. A finished row for the same Lesson is replaced.
   */
  /** The requests whose lesson already holds an upload here; enqueue leaves those out. */
  alreadyHolding(requests: readonly UploadRequest[]): UploadRequest[] {
    return requests.filter((request) => this.jobs.some((job) => job.lessonID === request.lessonID && holdsUpload(job)));
  }

  enqueue(requests: readonly UploadRequest[]): string[] {
    const ids: string[] = [];
    for (const request of requests) {
      if (this.jobs.some((job) => job.lessonID === request.lessonID && holdsUpload(job))) continue;
      const replaced = this.jobs.filter((job) => job.lessonID === request.lessonID).map((job) => job.id);
      this.jobs = this.jobs.filter((job) => !replaced.includes(job.id));
      for (const id of replaced) this.files.delete(id);
      this.sequence += 1;
      const id = `upload-${this.sequence}`;
      ids.push(id);
      this.files.set(id, request.file);
      this.jobs.push({
        id,
        courseID: request.courseID,
        revisionID: request.revisionID,
        lessonID: request.lessonID,
        lessonTitle: request.lessonTitle,
        fileName: request.file.name,
        sizeBytes: request.file.size,
        state: "QUEUED",
        uploadFraction: 0,
        processingPercent: null,
        message: null,
        failedAt: null,
        started: false,
      });
    }
    this.emit();
    this.pump();
    return ids;
  }

  /** A graceful pause: parts already on the wire finish and are saved; nothing new starts. */
  pause(id: string): void {
    const running = this.running.get(id);
    if (running) running.drain.abort();
    else if (this.find(id)?.state === "QUEUED") this.update(id, { state: "PAUSED" });
  }

  /** Continues a paused job, or one whose upload or attach failed, from what the server holds. */
  resume(id: string): void {
    const job = this.find(id);
    if (!job || !canRetry(job) || !this.files.has(id)) return;
    this.update(id, { state: "QUEUED", message: null, failedAt: null });
    this.pump();
  }

  /**
   * Stops a job and discards its saved parts. The Lesson keeps the video it had: a job's video is
   * only ever selected after its upload completed.
   */
  async cancel(id: string): Promise<void> {
    const job = this.find(id);
    if (!job || !canCancel(job)) return;
    const running = this.running.get(id);
    this.jobs = this.jobs.filter((candidate) => candidate.id !== id);
    this.files.delete(id);
    this.emit();
    if (running) {
      this.running.delete(id);
      running.abort.abort();
      // Let the aborted run settle first, so a checkpoint it was still writing cannot outlive the
      // discard below.
      await running.settled;
    }
    if (job.started || running) {
      try {
        await this.deps.cancelSaved(this.inputFor(job, new AbortController(), new AbortController()));
      } catch {
        // The saved upload stays listed on the Lesson's own control, which can discard it later.
      }
    }
    this.pump();
  }

  /** Removes a finished or failed row from the list. Nothing on the server changes. */
  dismiss(id: string): void {
    const job = this.find(id);
    if (!job || !canDismiss(job) || this.running.has(id)) return;
    this.jobs = this.jobs.filter((candidate) => candidate.id !== id);
    this.files.delete(id);
    this.emit();
  }

  /** Removes finished rows from the list. Nothing on the server changes. */
  clearFinished(): void {
    this.jobs = this.jobs.filter((job) => job.state !== "READY" && job.state !== "SUPERSEDED");
    this.emit();
  }

  /**
   * Stops every transfer (hard stop; completed parts stay saved for the Lesson control's Resume)
   * and forgets the queue. Called when the instructor workspace unmounts.
   */
  dispose(): void {
    for (const running of this.running.values()) running.abort.abort();
    this.running.clear();
    this.jobs = [];
    this.files.clear();
    this.emit();
  }

  private find(id: string): UploadJob | undefined {
    return this.jobs.find((job) => job.id === id);
  }

  private update(id: string, patch: Partial<UploadJob>): void {
    this.jobs = this.jobs.map((job) => (job.id === id ? { ...job, ...patch } : job));
    this.emit();
  }

  private emit(): void {
    const snapshot = this.snapshot();
    for (const listener of this.listeners) listener(snapshot);
  }

  private inputFor(job: UploadJob, abort: AbortController, drain: AbortController): ResumableInput {
    // The same checkpoint key as the Lesson's own video control, so either can resume the other.
    return {
      courseID: job.courseID,
      revisionID: job.revisionID,
      lessonID: job.lessonID,
      kind: "VIDEO",
      storageKeyId: `video-${job.lessonID}`,
      contentType: "video/mp4",
      locale: this.deps.locale(),
      csrf: this.deps.csrf() ?? "",
      signal: abort.signal,
      drain: drain.signal,
    };
  }

  private pump(): void {
    while (this.running.size < this.options.concurrency) {
      const next = this.jobs.find((job) => job.state === "QUEUED" && !this.running.has(job.id));
      if (!next) return;
      const file = this.files.get(next.id);
      if (!file) return;
      const running = { file, abort: new AbortController(), drain: new AbortController() } as Running;
      this.running.set(next.id, running);
      this.update(next.id, { state: "UPLOADING", message: null, started: true });
      running.settled = this.run(next.id, running).catch(() => undefined);
    }
  }

  private async run(id: string, running: Running): Promise<void> {
    const job = this.find(id);
    if (!job) return;
    const csrf = this.deps.csrf();
    if (!csrf) {
      this.running.delete(id);
      this.update(id, { state: "FAILED", failedAt: "UPLOAD", message: this.deps.messages.csrfMissing });
      this.pump();
      return;
    }
    const input = this.inputFor(job, running.abort, running.drain);
    let completion: MultipartCompletionResult;
    try {
      completion = await this.deps.upload(running.file, input, (fraction) => {
        if (this.running.get(id) === running) this.update(id, { uploadFraction: fraction });
      });
    } catch (error) {
      if (this.running.get(id) !== running) return; // cancelled or disposed
      this.running.delete(id);
      if (this.deps.isPause(error)) this.update(id, { state: "PAUSED", message: null });
      else this.update(id, { state: "FAILED", failedAt: "UPLOAD", message: this.deps.describeError(error) });
      this.pump();
      return;
    }
    if (this.running.get(id) !== running) return;
    this.running.delete(id);
    this.update(id, { state: "ATTACHING", uploadFraction: 1 });
    this.pump();
    let attached: { selected: boolean };
    try {
      attached = await this.deps.attach(job, running.file, completion, csrf);
    } catch (error) {
      // The bytes are stored and the checkpoint kept: Retry completes and attaches again.
      this.update(id, { state: "FAILED", failedAt: "ATTACH", message: this.deps.describeError(error) });
      return;
    }
    // The video is selected now; bookkeeping after this point must not report the job as failed.
    try {
      this.deps.acknowledge(input, completion.sha256_hex);
    } catch {
      // A leftover checkpoint is cleared by the Lesson control's saved-upload panel.
    }
    this.notifyCourse(job.courseID);
    if (!attached.selected) {
      this.update(id, { state: "SUPERSEDED", message: this.deps.messages.superseded });
      return;
    }
    this.update(id, { state: "PROCESSING", processingPercent: null });
    await this.watch(id, completion.asset_version_id);
  }

  private notifyCourse(courseID: string): void {
    try {
      this.deps.onCourseChanged(courseID);
    } catch {
      // A listener's failure says nothing about the upload.
    }
  }

  private async watch(id: string, assetVersionID: string): Promise<void> {
    const deadline = Date.now() + this.options.pollTimeoutMs;
    while (this.find(id)) {
      try {
        const status = await this.deps.status(assetVersionID);
        if (!this.find(id)) return;
        if (this.deps.isReady(status.state)) {
          this.update(id, { state: "READY", processingPercent: 100, message: null });
          this.notifyCourse(this.find(id)!.courseID);
          return;
        }
        if (this.deps.isTerminal(status.state)) {
          this.update(id, { state: "FAILED", failedAt: "PROCESSING", message: this.deps.messages.processingFailed(status.state) });
          this.notifyCourse(this.find(id)!.courseID);
          return;
        }
        const progress = processingProgressOf(status);
        if (progress) this.update(id, { processingPercent: progress.percent });
      } catch (error) {
        if (!this.find(id)) return;
        if (this.deps.isPermanentStatusError(error)) {
          this.update(id, { state: "FAILED", failedAt: "PROCESSING", message: this.deps.describeError(error) });
          return;
        }
        // A transient status failure says nothing about the video; keep watching.
      }
      if (Date.now() > deadline) {
        // Processing continues on the server; the Lesson's own control keeps reporting it.
        this.update(id, { state: "FAILED", failedAt: "PROCESSING", message: this.deps.messages.processingTimeout });
        return;
      }
      await this.deps.wait(this.options.pollMs);
    }
  }
}
