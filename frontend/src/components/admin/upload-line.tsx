"use client";

import Link from "next/link";
import { adminMessage } from "@/lib/admin/messages";
import { strings } from "@/lib/strings";
import { useFilmJobs, useUploads } from "@/lib/upload/upload-provider";
import { FileName } from "./file-name";
import { textButtonClass } from "./panel";
import { ProgressBar } from "./upload-field";

const copy = strings.content.ownVideo;

/**
 * The line at the bottom of every admin page while this browser sends a film (spec 005, D18). It stands
 * at the end of the page and stays in view, so it covers nothing that cannot be scrolled out from
 * under it.
 */
export function UploadLine() {
  const { queue, open } = useUploads();
  const jobs = useFilmJobs();
  const job = jobs.find((film) => film.status === "sending" || film.status === "stopped" || film.status === "queued") ?? jobs.at(-1);
  if (!job) return null;
  const percent = Math.floor((job.sentBytes / job.size) * 100);
  const { at, of } = queue.position;
  const state =
    job.status === "sent" ? copy.line.sent : job.status === "failed" ? adminMessage(job.error) : job.status === "stopped" ? copy.line.stopped : copy.line.sending(percent);
  return (
    <section
      aria-label={copy.line.aria}
      data-testid="upload-line"
      data-status={job.status}
      className="sticky bottom-0 z-30 border-t border-border bg-card pb-[env(safe-area-inset-bottom)] shadow-lg"
    >
      <div className="flex flex-wrap items-center gap-x-4 px-4 pt-2 sm:px-8">
        <div className="min-w-0 flex-[1_1_220px] pb-1.5">
          <div className="flex items-baseline justify-between gap-3 text-[13px]">
            <span className="min-w-0 truncate font-semibold">
              <FileName name={job.name} />
            </span>
            {of > 1 ? <span className="shrink-0 text-muted-foreground">{copy.line.of(at, of)}</span> : null}
          </div>
          {job.status === "failed" || job.status === "sent" ? null : (
            <div className="mt-1.5">
              <ProgressBar fraction={job.sentBytes / job.size} label={copy.progressAria(job.name)} />
            </div>
          )}
          <p className={job.status === "failed" ? "mt-1 text-[13px] text-destructive" : "mt-1 text-[13px] text-nav-muted"}>{state}</p>
        </div>
        <div className="flex shrink-0 gap-2">
          {job.status === "sending" || job.status === "stopped" ? (
            <button
              type="button"
              className={textButtonClass}
              onClick={() => (job.status === "sending" ? void queue.pause(job.itemID) : queue.goOn(job.itemID))}
            >
              {job.status === "sending" ? copy.pause : copy.line.goOn}
            </button>
          ) : null}
          <Link
            href={job.href}
            className={textButtonClass}
            onClick={(event) => {
              // On the page of its series the lesson opens there, after the question about unsaved changes.
              if (open(job.itemID)) event.preventDefault();
            }}
          >
            {copy.line.open}
          </Link>
        </div>
      </div>
      {/* Heard once at each change of state, without the percentage. */}
      <p role="status" className="sr-only">
        {job.status === "sending" || job.status === "queued" ? "" : state}
      </p>
    </section>
  );
}
