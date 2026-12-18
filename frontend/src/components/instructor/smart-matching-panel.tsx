"use client";

import * as React from "react";
import { Upload } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select } from "@/components/ui/select";
import { addLesson } from "@/lib/api/authoring";
import type { SectionWire } from "@/lib/api/catalog";
import { ACCEPTED_VIDEO_CONTENT_TYPES, MAX_BROWSER_UPLOAD_BYTES } from "@/lib/api/media-upload";
import { currentCSRFToken } from "@/lib/identity/session";
import { useLocale } from "@/lib/i18n/locale-provider";
import {
  STRONG_MATCH,
  checkMatches,
  eligibleCurriculum,
  matchFiles,
  type MatchDestination,
  type MatchRow,
} from "./smart-matching";
import { lessonsHoldingUploads } from "./upload-manager";
import { useUploadManager } from "./upload-manager-provider";

const LIMITS = { contentTypes: ACCEPTED_VIDEO_CONTENT_TYPES as readonly string[], maxBytes: MAX_BROWSER_UPLOAD_BYTES };

function fill(template: string, values: Record<string, string | number>): string {
  return Object.entries(values).reduce((text, [key, value]) => text.split(`{${key}}`).join(String(value)), template);
}

function describeReason(
  row: MatchRow,
  manual: boolean,
  copy: { POSITION: string; NUMBER: string; TITLE: string; NONE: string; MANUAL: string },
): string {
  if (row.destination.kind === "LESSON" && !manual && row.reason) {
    if (row.reason.kind === "POSITION") return fill(copy.POSITION, { section: row.reason.section, lesson: row.reason.lesson });
    if (row.reason.kind === "NUMBER") return fill(copy.NUMBER, { lesson: row.reason.lesson });
    return copy.TITLE;
  }
  // A proposal the Instructor changed is their choice; a file that never had one says so.
  return row.reason || row.destination.kind === "LESSON" ? copy.MANUAL : copy.NONE;
}

function megabytes(bytes: number): string {
  return `${(bytes / (1024 * 1024)).toFixed(bytes < 10 * 1024 * 1024 ? 1 : 0)} MB`;
}

/**
 * Smart Matching (D-119 item 12): many videos selected at once, each proposed to a Lesson, each
 * confirmed by the Instructor. Nothing is created or uploaded before Confirm; on Confirm the new
 * Lessons are created first, and only when all of them exist are the uploads handed to the
 * workspace upload queue.
 */
export function SmartMatchingPanel({
  courseID,
  revisionID,
  sections,
  busy,
  onContentChanged,
}: {
  courseID: string;
  revisionID: string;
  sections: SectionWire[];
  busy: boolean;
  onContentChanged: () => void | Promise<void>;
}) {
  const { locale, t } = useLocale();
  const labels = t.instructor.matching;
  const manager = useUploadManager();
  const input = React.useRef<HTMLInputElement>(null);
  const files = React.useRef<File[]>([]);
  const [rows, setRows] = React.useState<MatchRow[] | null>(null);
  const [creating, setCreating] = React.useState(false);
  const [error, setError] = React.useState<string | null>(null);
  const [notice, setNotice] = React.useState<string | null>(null);
  const titleID = React.useId();

  const curriculum = React.useMemo(() => eligibleCurriculum(sections), [sections]);
  const queuedJobs = manager?.jobs;
  const queued = React.useMemo(() => lessonsHoldingUploads(queuedJobs ?? []), [queuedJobs]);
  const check = React.useMemo(() => (rows ? checkMatches(rows, sections, LIMITS, queued) : null), [rows, sections, queued]);

  if (!manager || sections.length === 0) return null;

  const title = (entry: { title_ar: string; title_en: string }) => (locale === "ar" ? entry.title_ar : entry.title_en) || entry.title_en || entry.title_ar;

  const choose = (index: number, value: string) => {
    setRows((current) => {
      if (!current) return current;
      const next = [...current];
      const row = next[index];
      let destination: MatchDestination;
      if (value === "SKIP") destination = { kind: "SKIP" };
      else if (value === "NEW") {
        const previous = row.destination.kind === "NEW" ? row.destination : null;
        destination = previous ?? { kind: "NEW", sectionID: sections[sections.length - 1].id, titleAr: "", titleEn: "" };
      } else if (value === "") destination = { kind: "NONE" };
      else destination = { kind: "LESSON", lessonID: value };
      next[index] = { ...row, destination };
      return next;
    });
  };

  const editNew = (index: number, patch: Partial<Extract<MatchDestination, { kind: "NEW" }>>) => {
    setRows((current) => {
      if (!current) return current;
      const next = [...current];
      const row = next[index];
      if (row.destination.kind !== "NEW") return current;
      next[index] = { ...row, destination: { ...row.destination, ...patch } };
      return next;
    });
  };

  const lessonTitleFor = (lessonID: string, fallback?: { titleAr: string; titleEn: string }) => {
    for (const entry of curriculum) {
      const lesson = entry.lessons.find((candidate) => candidate.id === lessonID);
      if (lesson) return title(lesson);
    }
    return fallback ? (locale === "ar" ? fallback.titleAr : fallback.titleEn) : "";
  };

  const confirm = async () => {
    if (!rows || !check?.canConfirm || creating) return;
    setError(null);
    const csrf = currentCSRFToken();
    if (!csrf) {
      setError(t.instructor.uploads.csrfMissing);
      return;
    }
    setCreating(true);
    const next = [...rows];
    const newTitles = new Map<string, { titleAr: string; titleEn: string }>();
    try {
      for (let index = 0; index < next.length; index += 1) {
        const destination = next[index].destination;
        if (destination.kind !== "NEW") continue;
        const created = await addLesson({
          courseID,
          revisionID,
          sectionID: destination.sectionID,
          titleAr: destination.titleAr.trim(),
          titleEn: destination.titleEn.trim(),
          locale,
          csrf,
        });
        newTitles.set(created.id, { titleAr: destination.titleAr.trim(), titleEn: destination.titleEn.trim() });
        // A created Lesson becomes an ordinary destination, so confirming again never makes it twice.
        next[index] = { ...next[index], destination: { kind: "LESSON", lessonID: created.id } };
      }
    } catch {
      setRows(next);
      setError(labels.createFailed);
      setCreating(false);
      await onContentChanged();
      return;
    }
    const requests = next.flatMap((row, index) =>
      row.destination.kind === "LESSON"
        ? [{
            courseID,
            revisionID,
            lessonID: row.destination.lessonID,
            lessonTitle: lessonTitleFor(row.destination.lessonID, newTitles.get(row.destination.lessonID)),
            file: files.current[index],
          }]
        : [],
    );
    // A lesson that started uploading between the check and this confirm is left alone, and said so:
    // the count is of uploads that really started.
    const skipped = manager.enqueue(requests);
    setCreating(false);
    setRows(null);
    files.current = [];
    const started = fill(labels.started, { count: requests.length - skipped.length });
    setNotice(
      skipped.length === 0
        ? started
        : `${started} ${fill(labels.alreadyUploading, { lessons: skipped.map((request) => request.lessonTitle).join(locale === "ar" ? "، " : ", ") })}`,
    );
    await onContentChanged();
  };

  return (
    <section aria-labelledby={titleID} className="space-y-3 rounded-lg border border-border p-4" data-testid="smart-matching">
      <div className="flex flex-wrap items-center gap-3">
        <h4 id={titleID} className="font-display text-sm font-bold text-foreground">
          {rows ? labels.title : labels.action}
        </h4>
        {!rows ? (
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={busy}
            onClick={() => input.current?.click()}
            data-testid="smart-matching-select"
          >
            <Upload className="size-4" aria-hidden="true" />
            {labels.action}
          </Button>
        ) : null}
        <input
          ref={input}
          type="file"
          multiple
          accept={ACCEPTED_VIDEO_CONTENT_TYPES.join(",")}
          className="sr-only"
          tabIndex={-1}
          aria-hidden="true"
          data-testid="smart-matching-files"
          onChange={(event) => {
            const selected = Array.from(event.target.files ?? []);
            event.target.value = "";
            if (selected.length === 0) return;
            files.current = selected;
            setNotice(null);
            setError(null);
            setRows(matchFiles(selected.map((file) => ({ name: file.name, size: file.size, type: file.type })), sections));
          }}
        />
      </div>
      <p className="text-xs text-muted-foreground">{rows ? labels.lead : labels.hint}</p>
      {notice ? (
        <p role="status" className="text-sm text-foreground" data-testid="smart-matching-notice">
          {notice}
        </p>
      ) : null}

      {rows && check ? (
        <>
          <ol className="space-y-3" data-testid="smart-matching-rows">
            {rows.map((row, index) => {
              const issues = check.issues[index];
              const destination = row.destination;
              const selectValue =
                destination.kind === "LESSON" ? destination.lessonID : destination.kind === "NEW" ? "NEW" : destination.kind === "SKIP" ? "SKIP" : "";
              const manual = destination.kind === "LESSON" && destination.lessonID !== row.proposedLessonID;
              const reason = describeReason(row, manual, labels.reason);
              const confidence = !manual && destination.kind === "LESSON" && row.reason ? (row.score >= STRONG_MATCH ? labels.strong : labels.check) : null;
              const selectID = `smart-matching-destination-${index}`;
              const issueID = `smart-matching-issue-${index}`;
              return (
                <li
                  key={`${row.file.name}-${index}`}
                  className={`space-y-2 rounded-md border p-3 ${issues.length > 0 ? "border-destructive/40" : "border-border"}`}
                  data-testid={`smart-matching-row-${index}`}
                  data-destination={destination.kind}
                  data-lesson-id={destination.kind === "LESSON" ? destination.lessonID : undefined}
                  data-resolved={issues.length === 0 ? "true" : "false"}
                >
                  <div className="flex flex-wrap items-baseline justify-between gap-2">
                    <p className="min-w-0 break-all text-sm font-semibold text-foreground" dir="auto">
                      {row.file.name}
                    </p>
                    <p className="text-xs text-muted-foreground">{megabytes(row.file.size)}</p>
                  </div>
                  <p className="text-xs text-muted-foreground" data-testid={`smart-matching-reason-${index}`}>
                    {reason}
                    {confidence ? ` · ${confidence}` : null}
                  </p>
                  <label htmlFor={selectID} className="block text-xs font-bold text-foreground">
                    {labels.destination}
                  </label>
                  <Select
                    id={selectID}
                    value={selectValue}
                    disabled={creating}
                    aria-invalid={issues.length > 0 || undefined}
                    aria-describedby={issues.length > 0 ? issueID : undefined}
                    onChange={(event) => choose(index, event.target.value)}
                    data-testid={selectID}
                  >
                    <option value="">{labels.chooseLesson}</option>
                    {curriculum.map((entry, sectionIndex) => (
                      <optgroup key={entry.section.id} label={`${sectionIndex + 1}. ${title(entry.section)}`}>
                        {entry.lessons.map((lesson, lessonIndex) => (
                          <option key={lesson.id} value={lesson.id}>
                            {`${sectionIndex + 1}.${lessonIndex + 1} ${title(lesson)}${lesson.video_asset_version_id ? ` (${labels.replaces})` : ""}`}
                          </option>
                        ))}
                      </optgroup>
                    ))}
                    <option value="NEW">{labels.newLesson}</option>
                    <option value="SKIP">{labels.skip}</option>
                  </Select>
                  {destination.kind === "NEW" ? (
                    <div className="grid gap-2 sm:grid-cols-3">
                      <label className="space-y-1 text-xs font-bold text-foreground">
                        <span>{labels.newLessonSection}</span>
                        <Select
                          value={destination.sectionID}
                          disabled={creating}
                          onChange={(event) => editNew(index, { sectionID: event.target.value })}
                          data-testid={`smart-matching-new-section-${index}`}
                        >
                          {sections.map((section, sectionIndex) => (
                            <option key={section.id} value={section.id}>
                              {`${sectionIndex + 1}. ${title(section)}`}
                            </option>
                          ))}
                        </Select>
                      </label>
                      <label className="space-y-1 text-xs font-bold text-foreground">
                        <span>{labels.newLessonTitleAr}</span>
                        <Input
                          dir="rtl"
                          lang="ar"
                          value={destination.titleAr}
                          disabled={creating}
                          onChange={(event) => editNew(index, { titleAr: event.target.value })}
                          data-testid={`smart-matching-new-title-ar-${index}`}
                        />
                      </label>
                      <label className="space-y-1 text-xs font-bold text-foreground">
                        <span>{labels.newLessonTitleEn}</span>
                        <Input
                          dir="ltr"
                          lang="en"
                          value={destination.titleEn}
                          disabled={creating}
                          onChange={(event) => editNew(index, { titleEn: event.target.value })}
                          data-testid={`smart-matching-new-title-en-${index}`}
                        />
                      </label>
                    </div>
                  ) : null}
                  {issues.length > 0 ? (
                    <ul id={issueID} className="space-y-0.5 text-xs text-destructive" data-testid={`smart-matching-issues-${index}`}>
                      {issues.map((issue) => (
                        <li key={issue}>{labels.issue[issue]}</li>
                      ))}
                    </ul>
                  ) : null}
                </li>
              );
            })}
          </ol>
          <div className="space-y-2" aria-live="polite">
            <p className="text-sm text-foreground" data-testid="smart-matching-summary">
              {fill(labels.summary, {
                uploads: check.uploads,
                fills: check.fills,
                replacements: check.replacements,
                newLessons: check.newLessons,
                skipped: check.skipped,
              })}
            </p>
            {check.replacements > 0 ? <p className="text-xs text-muted-foreground">{t.instructor.uploads.keepsVideo}</p> : null}
            {check.unresolved > 0 ? (
              <p className="text-sm font-semibold text-destructive" data-testid="smart-matching-unresolved">
                {fill(labels.unresolved, { count: check.unresolved })}
              </p>
            ) : null}
            {creating ? <p role="status" className="text-sm text-muted-foreground">{labels.creating}</p> : null}
            {error ? (
              <p role="alert" className="text-sm text-destructive" data-testid="smart-matching-error">
                {error}
              </p>
            ) : null}
          </div>
          <div className="flex flex-wrap gap-2">
            <Button type="button" size="sm" disabled={!check.canConfirm || creating || busy} onClick={() => void confirm()} data-testid="smart-matching-confirm">
              {labels.confirm}
            </Button>
            <Button
              type="button"
              size="sm"
              variant="ghost"
              disabled={creating}
              onClick={() => {
                setRows(null);
                setError(null);
                files.current = [];
              }}
              data-testid="smart-matching-cancel"
            >
              {labels.cancel}
            </Button>
          </div>
        </>
      ) : null}
    </section>
  );
}
