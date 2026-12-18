"use client";

import * as React from "react";
import { ChevronDown, Upload } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useLocale } from "@/lib/i18n/locale-provider";
import { canCancel, canDismiss, canRetry, summarizeUploads, type UploadJob } from "./upload-manager";
import { useUploadManager } from "./upload-manager-provider";

function fill(template: string, values: Record<string, string | number>): string {
  return Object.entries(values).reduce((text, [key, value]) => text.split(`{${key}}`).join(String(value)), template);
}

/**
 * The workspace-wide upload indicator (D-119 item 12): how many uploads are moving, how many need
 * the Instructor, and the list itself with Pause / Resume / Cancel. It renders nothing while the
 * queue is empty.
 */
export function UploadQueueIndicator() {
  const manager = useUploadManager();
  const { t } = useLocale();
  const labels = t.instructor.uploads;
  const [open, setOpen] = React.useState(false);
  const panelID = React.useId();
  if (!manager || manager.jobs.length === 0) return null;
  const summary = summarizeUploads(manager.jobs);
  const parts = [
    summary.active > 0 ? fill(labels.indicatorActive, { count: summary.active }) : null,
    summary.attention > 0 ? fill(labels.indicatorAttention, { count: summary.attention }) : null,
    summary.ready > 0 ? fill(labels.indicatorDone, { count: summary.ready }) : null,
  ].filter(Boolean);

  return (
    <div className="fixed bottom-4 end-4 z-40 w-[min(24rem,calc(100vw-2rem))]" data-testid="upload-queue">
      {open ? (
        <section
          id={panelID}
          aria-label={labels.panelTitle}
          className="mb-2 max-h-[60vh] space-y-3 overflow-y-auto rounded-lg border border-border bg-card p-4 shadow-lg"
          data-testid="upload-queue-panel"
        >
          <h2 className="font-display text-sm font-bold text-foreground">{labels.panelTitle}</h2>
          <p className="text-xs text-muted-foreground">{labels.panelLead}</p>
          <ul className="space-y-2">
            {manager.jobs.map((job) => (
              <UploadJobRow key={job.id} job={job} />
            ))}
          </ul>
          {summary.ready > 0 || manager.jobs.some((job) => job.state === "SUPERSEDED") ? (
            <Button type="button" size="sm" variant="ghost" onClick={manager.clearFinished} data-testid="upload-queue-clear">
              {labels.clearFinished}
            </Button>
          ) : null}
        </section>
      ) : null}
      <Button
        type="button"
        variant={summary.attention > 0 ? "destructive" : "secondary"}
        className="ms-auto flex shadow-md"
        aria-expanded={open}
        aria-controls={open ? panelID : undefined}
        onClick={() => setOpen((value) => !value)}
        data-testid="upload-queue-toggle"
        data-active={summary.active}
        data-attention={summary.attention}
      >
        <Upload className="size-4" aria-hidden="true" />
        <span>{labels.indicator}</span>
        <span aria-live="polite" className="text-xs font-normal">
          {parts.join(" · ")}
        </span>
        <ChevronDown className={`size-4 transition-transform ${open ? "rotate-180" : ""}`} aria-hidden="true" />
      </Button>
    </div>
  );
}

function UploadJobRow({ job }: { job: UploadJob }) {
  const manager = useUploadManager()!;
  const { t } = useLocale();
  const labels = t.instructor.uploads;
  const percent =
    job.state === "PROCESSING" && job.processingPercent !== null
      ? fill(labels.processingPercent, { percent: job.processingPercent })
      : job.state === "UPLOADING" || job.state === "PAUSED" || (job.state === "FAILED" && job.uploadFraction < 1)
        ? fill(labels.uploadPercent, { percent: Math.floor(job.uploadFraction * 100) })
        : null;
  const bar = job.state === "PROCESSING" ? (job.processingPercent ?? 0) / 100 : job.uploadFraction;
  const canPause = job.state === "UPLOADING" || job.state === "QUEUED";
  return (
    <li className="space-y-1 rounded-md border border-border p-2" data-testid={`upload-job-${job.lessonID}`} data-state={job.state}>
      <p className="truncate text-sm font-semibold text-foreground" dir="auto">
        {job.lessonTitle}
      </p>
      <p className="truncate text-xs text-muted-foreground" dir="auto">
        {job.fileName}
      </p>
      <p className="text-xs text-foreground" data-testid={`upload-job-state-${job.lessonID}`}>
        {labels.state[job.state]}
        {percent ? ` · ${percent}` : null}
      </p>
      {job.state !== "READY" && job.state !== "SUPERSEDED" ? (
        <div className="h-1.5 overflow-hidden rounded-full bg-muted" aria-hidden="true">
          <div className="h-full bg-primary transition-[width]" style={{ width: `${Math.round(bar * 100)}%` }} />
        </div>
      ) : null}
      {job.message ? (
        <p className="text-xs text-destructive" role={job.state === "FAILED" ? "alert" : undefined}>
          {job.message}
        </p>
      ) : null}
      <div className="flex flex-wrap gap-1">
        {canPause ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => manager.pause(job.id)} data-testid={`upload-job-pause-${job.lessonID}`}>
            {labels.pause}
          </Button>
        ) : null}
        {canRetry(job) ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => manager.resume(job.id)} data-testid={`upload-job-resume-${job.lessonID}`}>
            {job.state === "FAILED" ? labels.retry : labels.resume}
          </Button>
        ) : null}
        {canCancel(job) ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => manager.cancel(job.id)} data-testid={`upload-job-cancel-${job.lessonID}`}>
            {labels.cancel}
          </Button>
        ) : null}
        {canDismiss(job) ? (
          <Button type="button" size="sm" variant="ghost" onClick={() => manager.dismiss(job.id)} data-testid={`upload-job-dismiss-${job.lessonID}`}>
            {labels.dismiss}
          </Button>
        ) : null}
      </div>
    </li>
  );
}
