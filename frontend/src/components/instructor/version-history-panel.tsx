"use client";

import { useId, useState } from "react";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import {
  getCourseHistory,
  previewRestore,
  restoreRevision,
  type PublishedRevision,
  type RestoreMode,
  type RestorePreview,
} from "@/lib/api/authoring";
import { currentCSRFToken } from "@/lib/identity/session";
import { describeApiError } from "@/lib/api/api-error";
import { History } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import { V3Badge } from "@/components/v3/v3-badge";
import { cn } from "@/lib/utils";
import { restorePreviewLines } from "./version-history-model";

/**
 * Version history (D-119 item 11). The Instructor picks a version they published and a mode, sees
 * the server's preview of exactly what the draft would become, and only then restores. Restoring
 * rewrites this draft and nothing else; publishing it is the ordinary publish.
 *
 * Drawn as the V3 prototype draws it (screen 19): a header control opening a drawer with the
 * published versions as a timeline. Choosing an earlier version opens its restore choices in place.
 */
export function VersionHistoryPanel({
  courseID,
  locale,
  labels,
  courseTitle,
  onRestored,
}: {
  courseID: string;
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
  courseTitle: string;
  onRestored: () => void | Promise<void>;
}) {
  const [open, setOpen] = useState(false);
  const [history, setHistory] = useState<PublishedRevision[] | null>(null);
  const [selected, setSelected] = useState<string>("");
  const [mode, setMode] = useState<RestoreMode>("FULL_CONTENT");
  const [preview, setPreview] = useState<RestorePreview | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const modeName = useId();
  const dateFormat = new Intl.DateTimeFormat(locale === "ar" ? "ar-KW" : "en-GB", { dateStyle: "medium", timeStyle: "short" });

  // Read afresh on every open: the drawer stays mounted across the builder's steps, and a version
  // published since the last open must appear (and the live badge move) before anything is restored.
  async function load() {
    setHistory(null);
    setSelected("");
    setPreview(null);
    setMessage(null);
    setError(null);
    try {
      setHistory(await getCourseHistory({ courseID, locale }));
    } catch {
      setError(labels.historyFailed);
    }
  }

  function choose(next: { selected?: string; mode?: RestoreMode }) {
    if (next.selected !== undefined) setSelected(next.selected);
    if (next.mode !== undefined) setMode(next.mode);
    // A preview describes one exact choice; any change asks for a new one.
    setPreview(null);
    setMessage(null);
  }

  async function run(kind: "preview" | "restore") {
    if (busy || !selected) return;
    setError(null);
    setMessage(null);
    const csrf = currentCSRFToken();
    if (!csrf) {
      setError(labels.historyRestoreFailed);
      return;
    }
    setBusy(true);
    try {
      const input = { courseID, sourceRevisionID: selected, mode, locale, csrf };
      if (kind === "preview") {
        setPreview(await previewRestore(input));
      } else {
        await restoreRevision(input);
        setPreview(null);
        setMessage(labels.historyRestored);
        await onRestored();
      }
    } catch (cause) {
      setError(describeApiError(cause, locale) || labels.historyRestoreFailed);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Sheet
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        if (next) void load();
      }}
    >
      <SheetTrigger asChild>
        <Button type="button" variant="outline" data-testid="version-history-open">
          <History className="size-[18px]" aria-hidden />
          {labels.historyTitle}
        </Button>
      </SheetTrigger>
      <SheetContent
        side="right"
        closeLabel={labels.historyClose}
        className="w-[92vw] max-w-[560px] overflow-y-auto"
        data-testid="version-history"
      >
        <SheetTitle className="pe-8 text-[1.35rem]">{labels.historyTitle}</SheetTitle>
        <SheetDescription>
          <bdi>{courseTitle}</bdi>
        </SheetDescription>
        <p className="text-xs text-muted-foreground">{labels.historyHelp}</p>
        {history !== null && history.length === 0 ? (
          <p className="mt-2 text-sm text-muted-foreground">{labels.historyEmpty}</p>
        ) : null}
        {history !== null && history.length > 0 ? (
          <ol className="mt-3" aria-label={labels.historyTitle}>
            {history.map((entry, index) => {
              const chosen = selected === entry.id;
              const last = index === history.length - 1;
              return (
                <li key={entry.id} className="relative flex gap-3 pb-5">
                  {/* The timeline: a dot per version on one rail, filled for the live one. */}
                  {!last ? <span aria-hidden className="absolute start-[6px] top-4 h-full w-0.5 bg-gx-blue-200" /> : null}
                  <span
                    aria-hidden
                    className={cn(
                      "relative mt-1 size-3.5 shrink-0 rounded-full border-2 border-primary",
                      entry.live ? "bg-primary" : "bg-card",
                    )}
                  />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-start justify-between gap-2">
                      <div className="min-w-0 text-sm text-foreground" data-testid={`history-revision-${entry.revision_number}`}>
                        <span className="flex flex-wrap items-center gap-2 font-bold">
                          {labels.historyVersion.replace("{number}", String(entry.revision_number))}
                          {entry.live ? <V3Badge tone="live">{labels.historyLive}</V3Badge> : null}
                        </span>
                        {entry.published_at ? (
                          <span className="block text-xs text-muted-foreground">
                            {dateFormat.format(new Date(entry.published_at))}
                          </span>
                        ) : null}
                        <span className="block text-xs text-muted-foreground">
                          {labels.historyCounts
                            .replace("{sections}", String(entry.sections))
                            .replace("{lessons}", String(entry.lessons))}
                        </span>
                      </div>
                      {/* One control per version, and it says whether that version's restore
                          choices are the ones open below it. */}
                      <Button
                        type="button"
                        size="sm"
                        variant={chosen ? "secondary" : "outline"}
                        aria-expanded={chosen}
                        aria-controls={`${modeName}-restore-${entry.id}`}
                        onClick={() => choose({ selected: chosen ? "" : entry.id })}
                      >
                        {labels.historyChoose}
                      </Button>
                    </div>
                    {chosen ? (
                      <div id={`${modeName}-restore-${entry.id}`} className="mt-3 space-y-3 rounded-md border border-border bg-muted/40 p-3">
                        <fieldset>
                          <legend className="font-display text-xs font-bold text-foreground">{labels.historyModeLabel}</legend>
                          {(
                            [
                              ["FULL_CONTENT", labels.historyModeFull, labels.historyModeFullHelp],
                              ["STRUCTURE_ONLY", labels.historyModeStructure, labels.historyModeStructureHelp],
                            ] as const
                          ).map(([value, name, help]) => (
                            <label key={value} className="mt-1 flex items-start gap-2 text-xs text-foreground">
                              <input type="radio" name={modeName} checked={mode === value} onChange={() => choose({ mode: value })} />
                              <span>
                                <span className="font-semibold">{name}</span>
                                <span className="block text-muted-foreground">{help}</span>
                              </span>
                            </label>
                          ))}
                        </fieldset>
                        <div className="flex flex-wrap gap-2">
                          <Button type="button" size="sm" variant="outline" disabled={busy} onClick={() => void run("preview")} data-testid="history-preview">
                            {labels.historyPreview}
                          </Button>
                          <Button type="button" size="sm" disabled={busy || preview === null} onClick={() => void run("restore")} data-testid="history-restore">
                            {labels.historyRestore}
                          </Button>
                        </div>
                        {preview ? (
                          <ul className="space-y-0.5 rounded-md bg-card px-3 py-2 text-xs text-foreground" role="status" data-testid="history-preview-result">
                            {restorePreviewLines(preview, labels).map((line) => (
                              <li key={line}>{line}</li>
                            ))}
                          </ul>
                        ) : null}
                      </div>
                    ) : null}
                  </div>
                </li>
              );
            })}
          </ol>
        ) : null}
        {message ? (
          <p role="status" className="mt-2 text-sm text-foreground">
            {message}
          </p>
        ) : null}
        {error ? (
          <p role="alert" className="mt-2 text-sm text-destructive">
            {error}
          </p>
        ) : null}
      </SheetContent>
    </Sheet>
  );
}
