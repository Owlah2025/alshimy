"use client";

import { useId, useState } from "react";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { moveLesson } from "@/lib/api/authoring";
import { currentCSRFToken } from "@/lib/identity/session";
import { describeApiError } from "@/lib/api/api-error";

/**
 * Moves one Lesson to another Section of the same Course (D-119 item 9).
 *
 * Unlike the release control beside it, this edits the draft: nothing changes for Students until
 * the revision is published, and the help text says so. On success the builder re-reads the
 * revision, so the Lesson is shown where the server placed it.
 */
export function LessonMoveControl({
  courseID,
  revisionID,
  lessonID,
  targets,
  disabled,
  locale,
  labels,
  onMoved,
}: {
  courseID: string;
  revisionID: string;
  lessonID: string;
  targets: { id: string; title: string }[];
  disabled: boolean;
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
  onMoved: () => void | Promise<void>;
}) {
  const [destination, setDestination] = useState(targets[0]?.id ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const selectID = useId();
  const helpID = useId();
  if (targets.length === 0) return null;
  const selected = targets.some((target) => target.id === destination) ? destination : targets[0].id;

  async function move() {
    if (saving || disabled) return;
    setError(null);
    const csrf = currentCSRFToken();
    if (!csrf) {
      setError(labels.moveFailed);
      return;
    }
    setSaving(true);
    try {
      await moveLesson({ courseID, revisionID, lessonID, sectionID: selected, locale, csrf });
      await onMoved();
    } catch (cause) {
      setError(describeApiError(cause, locale) || labels.moveFailed);
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="rounded-md border border-border bg-background px-3 py-2" data-testid="lesson-move-control">
      <label htmlFor={selectID} className="font-display text-sm font-bold leading-snug text-foreground">
        {labels.moveLabel}
      </label>
      <p id={helpID} className="mt-1 text-xs leading-relaxed text-muted-foreground">
        {labels.moveHelp}
      </p>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        <select
          id={selectID}
          value={selected}
          disabled={saving || disabled}
          aria-describedby={helpID}
          onChange={(event) => setDestination(event.target.value)}
          data-testid="lesson-move-destination"
          className="min-w-0 max-w-full rounded-md border border-border bg-background px-2 py-1.5 text-xs text-foreground focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          {targets.map((target) => (
            <option key={target.id} value={target.id}>
              {target.title}
            </option>
          ))}
        </select>
        <button
          type="button"
          disabled={saving || disabled}
          onClick={() => void move()}
          data-testid="lesson-move-submit"
          className="rounded-md border border-border px-3 py-1.5 text-xs font-semibold text-foreground transition-colors hover:bg-accent disabled:opacity-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          {labels.moveAction}
        </button>
      </div>
      {error ? (
        <p role="alert" className="mt-1 text-xs text-destructive" data-testid="lesson-move-error">
          {error}
        </p>
      ) : null}
    </div>
  );
}
