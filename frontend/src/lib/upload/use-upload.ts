"use client";

import * as React from "react";
import { browserUploadDeps } from "./browser";
import { retryProcessing, uploadFile, UploadError, type AttachedKind, type UploadedFile } from "./upload";

export type UploadState =
  | { phase: "idle" }
  | { phase: "uploading"; name: string; size: number; fraction: number }
  | { phase: "processing"; name: string; size: number }
  | { phase: "ready"; name: string; size: number; file: UploadedFile }
  | { phase: "failed"; name: string; size: number; error: unknown; canContinue: boolean };

/**
 * One file field's upload. `start` sends a file; `retry` continues it after a failure, from the
 * parts that arrived or, when the bytes are all stored, by preparing the file again. Leaving the
 * page stops the sending and keeps what arrived, so choosing the same file again continues it.
 */
export function useUpload(kind: AttachedKind, onReady?: (file: UploadedFile, name: string) => void) {
  const [state, setState] = React.useState<UploadState>({ phase: "idle" });
  const running = React.useRef<AbortController | null>(null);
  const current = React.useRef<{ file: File; storedAssetID?: string } | null>(null);
  const ready = React.useRef(onReady);
  React.useEffect(() => {
    ready.current = onReady;
  });

  React.useEffect(() => () => running.current?.abort(), []);

  const busy = state.phase === "uploading" || state.phase === "processing";
  React.useEffect(() => {
    if (!busy) return;
    const warn = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [busy]);

  const run = React.useCallback(async () => {
    const job = current.current;
    if (!job) return;
    running.current?.abort();
    const controller = new AbortController();
    running.current = controller;
    const { file } = job;
    const about = { name: file.name, size: file.size };
    const show = (next: UploadState) => {
      if (running.current === controller && !controller.signal.aborted) setState(next);
    };
    const deps = browserUploadDeps();
    try {
      show(job.storedAssetID ? { phase: "processing", ...about } : { phase: "uploading", ...about, fraction: 0 });
      const uploaded = job.storedAssetID
        ? await retryProcessing(deps, job.storedAssetID, controller.signal)
        : await uploadFile(
            deps,
            kind,
            file,
            (progress) =>
              show(
                progress.phase === "processing"
                  ? { phase: "processing", ...about }
                  : { phase: "uploading", ...about, fraction: progress.sentBytes / progress.totalBytes },
              ),
            controller.signal,
          );
      if (controller.signal.aborted) return;
      show({ phase: "ready", ...about, file: uploaded });
      ready.current?.(uploaded, file.name);
    } catch (error) {
      if (controller.signal.aborted) return;
      job.storedAssetID = error instanceof UploadError ? error.retryAssetID : undefined;
      const canContinue = !(error instanceof UploadError) || ["INTERRUPTED", "PROCESSING_FAILED"].includes(error.code);
      show({ phase: "failed", ...about, error, canContinue });
    }
  }, [kind]);

  const start = React.useCallback(
    (file: File) => {
      current.current = { file };
      void run();
    },
    [run],
  );
  const reset = React.useCallback(() => {
    running.current?.abort();
    current.current = null;
    setState({ phase: "idle" });
  }, []);

  return { state, busy, start, retry: run, reset };
}
