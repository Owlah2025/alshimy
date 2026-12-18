"use client";

import * as React from "react";
import { useLocale } from "@/lib/i18n/locale-provider";
import { currentCSRFToken } from "@/lib/identity/session";
import {
  acknowledgeResumableUpload,
  cancelResumableUpload,
  uploadResumable,
} from "@/lib/api/media-multipart";
import {
  completeAndSelectLessonVideo,
  describeAssetState,
  getMediaAssetStatus,
  isReadyState,
  isTerminalState,
} from "@/lib/api/media-upload";
import { ProblemError } from "@/lib/api/problem";
import { describeUploadError } from "./resumable-upload-copy";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { isPausedUpload } from "./resumable-upload-controls";
import { UploadManager, summarizeUploads, type UploadJob, type UploadRequest } from "./upload-manager";

type UploadManagerContextValue = {
  jobs: UploadJob[];
  /** Queues what it can and returns the requests it did not: a lesson already holding an upload. */
  enqueue: (requests: UploadRequest[]) => UploadRequest[];
  pause: (id: string) => void;
  resume: (id: string) => void;
  cancel: (id: string) => void;
  clearFinished: () => void;
  dismiss: (id: string) => void;
  /** Called with the course ID whenever a queued video is selected or finishes processing. */
  onCourseChanged: (listener: (courseID: string) => void) => () => void;
};

const UploadManagerContext = React.createContext<UploadManagerContextValue | null>(null);

/**
 * One upload queue for the whole instructor workspace, so uploads keep running while the
 * Instructor moves between builder steps and pages, and the indicator can count them anywhere.
 */
export function UploadManagerProvider({ children }: { children: React.ReactNode }) {
  const { locale, t } = useLocale();
  const localeRef = React.useRef(locale);
  localeRef.current = locale;
  const labels = t.instructor.uploads;
  const labelsRef = React.useRef(labels);
  labelsRef.current = labels;
  const courseListeners = React.useRef(new Set<(courseID: string) => void>());
  const [jobs, setJobs] = React.useState<UploadJob[]>([]);

  const manager = React.useMemo(
    () =>
      new UploadManager({
        upload: (file, input, onProgress) => uploadResumable(file, input, (fraction) => onProgress(fraction)),
        attach: (job, file, completion, csrf) =>
          completeAndSelectLessonVideo({
            courseID: job.courseID,
            revisionID: job.revisionID,
            lessonID: job.lessonID,
            assetVersionID: completion.asset_version_id,
            providerEventID: completion.provider_event_id,
            storageObjectKey: completion.storage_object_key,
            storageObjectVersion: completion.storage_object_version,
            contentType: file.type,
            sizeBytes: file.size,
            sha256: completion.sha256_hex,
            locale: localeRef.current,
            csrf,
          }),
        acknowledge: acknowledgeResumableUpload,
        cancelSaved: cancelResumableUpload,
        status: (assetVersionID) => getMediaAssetStatus(assetVersionID, localeRef.current),
        isReady: isReadyState,
        isTerminal: isTerminalState,
        csrf: currentCSRFToken,
        isPause: isPausedUpload,
        isPermanentStatusError: (error) =>
          error instanceof ProblemError && error.problem.status >= 400 && error.problem.status < 500 && error.problem.status !== 429,
        describeError: (error) => describeUploadError(error, localeRef.current),
        wait: (ms) => new Promise((resolve) => setTimeout(resolve, ms)),
        onCourseChanged: (courseID) => {
          for (const listener of courseListeners.current) listener(courseID);
        },
        locale: () => localeRef.current,
        messages: {
          get csrfMissing() {
            return labelsRef.current.csrfMissing;
          },
          get superseded() {
            return labelsRef.current.superseded;
          },
          get processingTimeout() {
            return labelsRef.current.processingTimeout;
          },
          processingFailed: (state) => describeAssetState(state, localeRef.current),
        },
      }),
    [],
  );

  React.useEffect(() => manager.subscribe(setJobs), [manager]);
  // Leaving the instructor workspace stops the queue's transfers rather than leaving them running
  // with nothing on screen; completed parts stay saved for the Lesson control's Resume.
  React.useEffect(() => () => manager.dispose(), [manager]);

  // Closing the tab stops uploads that are still sending bytes. Their parts are saved, but the
  // Instructor has to come back and re-select the files, so the browser asks first.
  const sending = summarizeUploads(jobs).uploading > 0;
  React.useEffect(() => {
    if (!sending) return;
    const warn = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [sending]);
  // Leaving the workspace inside the product stops them too, so that is asked about as well.
  useLeaveGuard(
    sending,
    () => `/${localeRef.current}/instructor`,
    () => labelsRef.current.leaveWhileUploading,
  );

  // The actions are stable for the provider's life; only `jobs` changes as uploads move.
  const actions = React.useMemo(
    () => ({
      enqueue: (requests: UploadRequest[]) => {
        const skipped = manager.alreadyHolding(requests);
        manager.enqueue(requests);
        return skipped;
      },
      pause: (id: string) => manager.pause(id),
      resume: (id: string) => manager.resume(id),
      cancel: (id: string) => {
        void manager.cancel(id);
      },
      clearFinished: () => manager.clearFinished(),
      dismiss: (id: string) => manager.dismiss(id),
      onCourseChanged: (listener: (courseID: string) => void) => {
        courseListeners.current.add(listener);
        return () => {
          courseListeners.current.delete(listener);
        };
      },
    }),
    [manager],
  );
  const value = React.useMemo<UploadManagerContextValue>(() => ({ jobs, ...actions }), [jobs, actions]);

  return <UploadManagerContext.Provider value={value}>{children}</UploadManagerContext.Provider>;
}

/** The workspace upload queue, or null outside the instructor workspace. */
export function useUploadManager(): UploadManagerContextValue | null {
  return React.useContext(UploadManagerContext);
}
