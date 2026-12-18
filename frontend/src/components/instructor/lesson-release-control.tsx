"use client";

import { useId, useState } from "react";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import type { LessonReleaseState } from "@/lib/api/catalog";
import { setLessonRelease } from "@/lib/api/authoring";
import { currentCSRFToken } from "@/lib/identity/session";
import { describeApiError } from "@/lib/api/api-error";
import { lessonReleaseActions, lessonReleaseRefusal } from "./lesson-release-model";

/**
 * The Instructor's live release decision for one Lesson (D-119 item 6).
 *
 * # WHY BUTTONS AND NOT A CHECKBOX
 *
 * The public-preview checkbox beside this is saved with the revision and takes effect when it is
 * published. This is the opposite: a live action on the Lesson itself that applies to every Student
 * the moment the server accepts it. A button that names the action ("Lock temporarily") says that
 * plainly; a checkbox would read as one more field waiting for a save.
 *
 * The state shown is the server's after every change, never the one the click asked for: a refused
 * change leaves the state as it was and says why in the Instructor's language.
 */
export function LessonReleaseControl({
  courseID,
  lessonID,
  releaseState,
  locale,
  labels,
  onChanged,
}: {
  courseID: string;
  lessonID: string;
  releaseState?: LessonReleaseState;
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
  onChanged: () => void | Promise<void>;
}) {
  const [state, setState] = useState<LessonReleaseState>(releaseState ?? "RELEASED");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const helpID = useId();

  const stateLabel =
    state === "LOCKED"
      ? labels.releaseStateLocked
      : state === "UNRELEASED"
        ? labels.releaseStateUnreleased
        : labels.releaseStateReleased;
  const actionLabel = {
    release: labels.releaseActionRelease,
    hold: labels.releaseActionHold,
    lock: labels.releaseActionLock,
    unlock: labels.releaseActionUnlock,
  } as const;

  async function change(next: LessonReleaseState) {
    if (saving) return;
    setError(null);
    const csrf = currentCSRFToken();
    if (!csrf) {
      setError(labels.releaseFailed);
      return;
    }
    setSaving(true);
    try {
      const updated = await setLessonRelease({ courseID, lessonID, state: next, locale, csrf });
      setState(updated.release_state);
      await onChanged();
    } catch (cause) {
      const refusal = lessonReleaseRefusal(cause);
      setError(refusal ? labels[refusal] : describeApiError(cause, locale));
    } finally {
      setSaving(false);
    }
  }

  return (
    <div
      className="rounded-md border border-border bg-background px-3 py-2"
      data-testid="lesson-release-control"
      data-release-state={state}
    >
      <p className="font-display text-sm font-bold leading-snug text-foreground">
        {labels.releaseLabel}: <span data-testid="lesson-release-state">{stateLabel}</span>
      </p>
      <p id={helpID} className="mt-1 text-xs leading-relaxed text-muted-foreground">
        {labels.releaseHelp}
      </p>
      <div className="mt-2 flex flex-wrap gap-2">
        {lessonReleaseActions(state).map((action) => (
          <button
            key={action.kind}
            type="button"
            disabled={saving}
            aria-describedby={helpID}
            onClick={() => void change(action.to)}
            data-testid={`lesson-release-${action.kind}`}
            className="rounded-md border border-border px-3 py-1.5 text-xs font-semibold text-foreground transition-colors hover:bg-accent disabled:opacity-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            {actionLabel[action.kind]}
          </button>
        ))}
      </div>
      {error ? (
        <p role="alert" className="mt-1 text-xs text-destructive" data-testid="lesson-release-error">
          {error}
        </p>
      ) : null}
    </div>
  );
}
