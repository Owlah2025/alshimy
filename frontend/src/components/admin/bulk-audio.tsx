"use client";

import * as React from "react";
import Link from "next/link";
import { Upload } from "lucide-react";
import { EmptyState } from "@/components/common/empty-state";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { adminMessage } from "@/lib/admin/messages";
import { contentApi, type Item, type Series } from "@/lib/api/content";
import { formatBytes } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { browserUploadDeps } from "@/lib/upload/browser";
import { inParallel, lessonForName, matchStates, type MatchState } from "@/lib/upload/match";
import { acceptOf, retryProcessing, uploadFile, UploadError } from "@/lib/upload/upload";
import { cn } from "@/lib/utils";
import { FileName } from "./file-name";
import { textButtonClass } from "./panel";
import { AdminTable, Cell, RowHead } from "./table";
import { ProgressBar } from "./upload-field";

const copy = strings.content.bulk;
const SKIP = "skip";
/** Files on the way at once (US3). */
const PARALLEL_FILES = 3;

type Run =
  | { phase: "idle" }
  | { phase: "waiting" }
  | { phase: "uploading"; fraction: number }
  | { phase: "processing" }
  | { phase: "attaching" }
  | { phase: "done" }
  | { phase: "failed"; error: unknown };

type Row = {
  key: number;
  file: File;
  lessonID: string | null;
  skipped: boolean;
  run: Run;
  /** Stored but not prepared: a retry asks for the preparing alone. */
  storedAssetID?: string;
  /** Prepared but not on its lesson: a retry only attaches it. */
  readyAssetID?: string;
};

const stateClass: Record<MatchState, string> = {
  matched: "text-badge-completed-foreground",
  replace: "text-badge-ongoing-foreground",
  unmatched: "text-muted-foreground",
  conflict: "font-semibold text-destructive",
  skipped: "text-muted-foreground",
};

/** Bulk audio upload (US3): drop, check the proposed lessons, confirm, watch each row. */
export function BulkAudio({ series }: { series: Series }) {
  const [lessons, setLessons] = React.useState<Item[]>(series.lessons ?? []);
  const [rows, setRows] = React.useState<Row[]>([]);
  const [started, setStarted] = React.useState(false);
  const [over, setOver] = React.useState(false);
  const nextKey = React.useRef(0);
  const input = React.useRef<HTMLInputElement>(null);
  const leaving = React.useRef<AbortController | null>(null);

  React.useEffect(() => {
    const controller = new AbortController();
    leaving.current = controller;
    return () => controller.abort();
  }, []);

  const states = matchStates(rows, lessons);
  const ready = rows.filter((_, index) => states[index] === "matched" || states[index] === "replace");
  const unmatched = states.filter((state) => state === "unmatched").length;
  const conflict = states.includes("conflict");
  const taking = rows.filter((row) => row.run.phase !== "idle");
  const done = taking.filter((row) => row.run.phase === "done").length;
  const failed = taking.filter((row) => row.run.phase === "failed").length;
  const running = started && done + failed < taking.length;

  React.useEffect(() => {
    if (!running) return;
    const warn = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [running]);

  const change = (key: number, patch: Partial<Row>) =>
    setRows((list) => list.map((row) => (row.key === key ? { ...row, ...patch } : row)));

  const add = (files: Iterable<File>) => {
    const added = [...files].map((file) => ({
      key: nextKey.current++,
      file,
      lessonID: lessonForName(file.name, lessons)?.id ?? null,
      skipped: false,
      run: { phase: "idle" } as Run,
    }));
    setRows((list) => [...list, ...added]);
  };

  /** One row from its file to its lesson, or from the step it failed at. */
  const send = async (row: Row, retrying: boolean) => {
    const { signal } = leaving.current!;
    const show = (run: Run) => change(row.key, { run });
    if (signal.aborted) return;
    let assetID = row.readyAssetID;
    try {
      if (!assetID) {
        const deps = browserUploadDeps();
        show(row.storedAssetID ? { phase: "processing" } : { phase: "uploading", fraction: 0 });
        const uploaded = row.storedAssetID
          ? await retryProcessing(deps, row.storedAssetID, signal)
          : await uploadFile(
              deps,
              "AUDIO",
              row.file,
              (progress) =>
                show(
                  progress.phase === "processing"
                    ? { phase: "processing" }
                    : { phase: "uploading", fraction: progress.sentBytes / progress.totalBytes },
                ),
              signal,
            );
        assetID = uploaded.assetID;
        change(row.key, { readyAssetID: assetID });
      }
      show({ phase: "attaching" });
      const known = lessons.find((lesson) => lesson.id === row.lessonID)!;
      // The first try refuses a lesson that changed since this page opened; the retry is the admin's
      // answer to that, so it takes the lesson as it is now.
      const lesson = retrying ? await contentApi.getItem(known.id) : known;
      const saved = await contentApi.updateItem(lesson, { audio_asset_id: assetID });
      setLessons((list) => list.map((item) => (item.id === saved.id ? saved : item)));
      show({ phase: "done" });
    } catch (error) {
      if (signal.aborted) return;
      change(row.key, {
        run: { phase: "failed", error },
        storedAssetID: error instanceof UploadError ? error.retryAssetID : undefined,
      });
    }
  };

  const start = () => {
    setStarted(true);
    const going = new Set(ready.map((row) => row.key));
    setRows((list) => list.filter((row) => going.has(row.key)).map((row) => ({ ...row, run: { phase: "waiting" } })));
    void inParallel(ready, PARALLEL_FILES, (row) => send(row, false));
  };

  if (lessons.length === 0) {
    return (
      <div className="mt-5">
        <EmptyState headingLevel={2} title={copy.noLessons} description={copy.noLessonsBody} />
      </div>
    );
  }

  return (
    <div className="mt-5 flex flex-col gap-4">
      {!started ? (
        <div
          data-testid="drop-zone"
          onDragOver={(event) => {
            event.preventDefault();
            setOver(true);
          }}
          onDragLeave={() => setOver(false)}
          onDrop={(event) => {
            event.preventDefault();
            setOver(false);
            add(event.dataTransfer.files);
          }}
          className={cn(
            "flex flex-col items-center gap-2 rounded-lg border border-dashed px-4 py-8 text-center",
            over ? "border-primary bg-accent" : "border-input bg-card",
          )}
        >
          <Upload aria-hidden className="size-7 text-muted-foreground" />
          <p className="font-semibold text-heading">{copy.drop}</p>
          <p className="text-[13px] text-muted-foreground">{copy.dropHint}</p>
          <input
            ref={input}
            type="file"
            multiple
            accept={acceptOf("AUDIO")}
            aria-label={copy.choose}
            tabIndex={-1}
            className="sr-only"
            onChange={(event) => {
              add(event.target.files ?? []);
              event.target.value = "";
            }}
          />
          <Button type="button" variant="secondary" size="sm" className="mt-1" onClick={() => input.current?.click()}>
            {copy.choose}
          </Button>
        </div>
      ) : null}

      {rows.length > 0 ? (
        <>
          <AdminTable
            caption={copy.caption}
            testID="bulk-table"
            columns={[
              { label: copy.columns.file, className: "w-[34%]" },
              { label: copy.columns.lesson, className: "w-[38%]" },
              { label: copy.columns.state, className: "w-[28%]" },
            ]}
          >
            {rows.map((row, index) => {
              const lesson = lessons.find((item) => item.id === row.lessonID);
              return (
                <tr key={row.key}>
                  <RowHead>
                    <FileName name={row.file.name} />
                    <span className="block text-xs font-normal text-muted-foreground">{formatBytes(row.file.size)}</span>
                  </RowHead>
                  <Cell>
                    {started ? (
                      copy.lesson(lesson?.number ?? null, lesson?.title ?? "")
                    ) : (
                      <Select
                        controlSize="sm"
                        aria-label={copy.lessonFor(row.file.name)}
                        value={row.skipped ? SKIP : (row.lessonID ?? "")}
                        onChange={(event) => {
                          const value = event.target.value;
                          change(row.key, value === SKIP ? { skipped: true } : { skipped: false, lessonID: value });
                        }}
                      >
                        <option value="" disabled>
                          {copy.noLesson}
                        </option>
                        <option value={SKIP}>{copy.skip}</option>
                        {lessons.map((item) => (
                          <option key={item.id} value={item.id}>
                            {copy.lesson(item.number, item.title)}
                          </option>
                        ))}
                      </Select>
                    )}
                  </Cell>
                  <Cell>
                    {started ? (
                      <RowRun row={row} onRetry={() => void send(row, true)} />
                    ) : (
                      <span data-testid="match-state" data-state={states[index]} className={stateClass[states[index]]}>
                        {copy.states[states[index]]}
                      </span>
                    )}
                  </Cell>
                </tr>
              );
            })}
          </AdminTable>

          <div className="flex flex-wrap items-center justify-between gap-3">
            <p role="status" className="text-small text-nav-muted" data-testid="bulk-status">
              {started
                ? running
                  ? copy.running(done, taking.length)
                  : [done > 0 ? copy.finished(done) : null, failed > 0 ? copy.failed(failed) : null].filter(Boolean).join(" ")
                : conflict
                  ? copy.conflictNote
                  : [copy.count(ready.length, rows.length), unmatched > 0 ? copy.unmatchedNote(unmatched) : null]
                      .filter(Boolean)
                      .join(" ")}
            </p>
            {!started ? (
              <span className="flex flex-wrap gap-2">
                <Button type="button" variant="ghost" size="sm" onClick={() => setRows([])}>
                  {copy.again}
                </Button>
                <Button type="button" size="sm" disabled={conflict || ready.length === 0} onClick={start}>
                  {copy.confirm(ready.length)}
                </Button>
              </span>
            ) : !running ? (
              <span className="flex flex-wrap gap-2">
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => {
                    setRows([]);
                    setStarted(false);
                  }}
                >
                  {copy.again}
                </Button>
                <Button asChild size="sm">
                  <Link href={`/admin/series/${series.id}`}>{copy.back}</Link>
                </Button>
              </span>
            ) : null}
          </div>
        </>
      ) : null}
    </div>
  );
}

function RowRun({ row, onRetry }: { row: Row; onRetry: () => void }) {
  const { run } = row;
  const upload = strings.content.upload;
  switch (run.phase) {
    case "uploading": {
      const percent = Math.floor(run.fraction * 100);
      return (
        <span className="flex flex-col gap-1.5">
          <ProgressBar fraction={run.fraction} label={upload.progressAria(row.file.name)} />
          {upload.progress(percent)}
        </span>
      );
    }
    case "processing":
      return <>{upload.processing}</>;
    case "attaching":
      return <>{copy.attaching}</>;
    case "done":
      return <span className="text-badge-completed-foreground">{copy.done}</span>;
    case "failed":
      return (
        <span className="flex flex-wrap items-center gap-x-2">
          <span className="text-destructive">{adminMessage(run.error)}</span>
          <button type="button" className={textButtonClass} onClick={onRetry}>
            {strings.content.retry}
          </button>
        </span>
      );
    default:
      return <>{copy.waiting}</>;
  }
}
