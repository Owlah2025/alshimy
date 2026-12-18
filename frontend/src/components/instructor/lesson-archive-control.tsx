"use client";

import { useId, useState } from "react";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { archiveLesson } from "@/lib/api/authoring";
import { currentCSRFToken } from "@/lib/identity/session";
import { describeApiError } from "@/lib/api/api-error";
import { Button } from "@/components/ui/button";
import { lessonArchiveRefusal, lessonArchiveView } from "./lesson-archive-model";

/**
 * Archives a published Lesson (D-119). Like release, a live action on the Lesson, not a draft
 * edit: it applies at once, is permanent, and therefore asks once more before it runs. A draft
 * Lesson shows nothing here; the builder deletes it instead.
 */
export function LessonArchiveControl({
  courseID,
  lesson,
  locale,
  labels,
  onArchived,
}: {
  courseID: string;
  lesson: { id: string; published?: boolean; archived?: boolean };
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
  onArchived: () => void | Promise<void>;
}) {
  const [confirming, setConfirming] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const helpID = useId();
  const view = lessonArchiveView(lesson);
  if (view === "draft") return null;
  if (view === "archived") {
    return (
      <p className="rounded-md border border-border bg-muted px-3 py-2 text-xs text-muted-foreground" data-testid="lesson-archived-note">
        {labels.archivedHelp}
      </p>
    );
  }

  async function archive() {
    if (saving) return;
    setError(null);
    const csrf = currentCSRFToken();
    if (!csrf) {
      setError(labels.archiveFailed);
      return;
    }
    setSaving(true);
    try {
      await archiveLesson({ courseID, lessonID: lesson.id, locale, csrf });
      setConfirming(false);
      await onArchived();
    } catch (cause) {
      const refusal = lessonArchiveRefusal(cause);
      setError(refusal ? labels[refusal] : describeApiError(cause, locale) || labels.archiveFailed);
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="rounded-md border border-border bg-background px-3 py-2" data-testid="lesson-archive-control">
      <p className="font-display text-sm font-bold leading-snug text-foreground">{labels.archiveLabel}</p>
      <p id={helpID} className="mt-1 text-xs leading-relaxed text-muted-foreground">
        {labels.archiveHelp}
      </p>
      <div className="mt-2 flex flex-wrap items-center gap-2">
        {confirming ? (
          <>
            <Button
              type="button"
              size="sm"
              variant="destructive"
              disabled={saving}
              aria-describedby={helpID}
              onClick={() => void archive()}
              data-testid="lesson-archive-confirm"
            >
              {labels.archiveConfirm}
            </Button>
            <Button type="button" size="sm" variant="ghost" disabled={saving} onClick={() => setConfirming(false)}>
              {labels.archiveCancel}
            </Button>
          </>
        ) : (
          <Button
            type="button"
            size="sm"
            variant="outline"
            aria-describedby={helpID}
            onClick={() => setConfirming(true)}
            data-testid="lesson-archive-action"
          >
            {labels.archiveAction}
          </Button>
        )}
      </div>
      {error ? (
        <p role="alert" className="mt-2 text-xs text-destructive">
          {error}
        </p>
      ) : null}
    </div>
  );
}
