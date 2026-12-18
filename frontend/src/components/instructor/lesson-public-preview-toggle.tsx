"use client";

import { useEffect, useId, useState } from "react";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { setLessonPublicPreview } from "@/lib/api/authoring";
import { currentCSRFToken } from "@/lib/identity/session";
import { describeApiError } from "@/lib/api/api-error";
import { isReadyState } from "@/lib/api/media-upload";

/**
 * The Instructor's decision to open one lesson to everyone.
 *
 * # WHY A CHECKBOX AND NOT A SWITCH
 *
 * This is a property of the lesson being saved with the rest of the revision, not a
 * live switch that turns something on the moment it is flipped: the flag takes
 * effect when the Instructor publishes the version (D-119). A checkbox is the control that
 * already means "this is how I want it saved", and it comes with a real label, real
 * `:checked` semantics, and keyboard behaviour nobody has to re-implement.
 *
 * # WHY THE VIDEO STATE IS SHOWN RATHER THAN BLOCKING
 *
 * A lesson with no video cannot be offered free, and the control says so and stays
 * disabled — the server refuses it too, so agreeing here saves a pointless round
 * trip. But a video that is still PROCESSING is the ordinary case while a course is
 * being built, and the control stays usable: the intent is saved now and the public
 * player fails closed until the video is ready. Requiring the Instructor to come
 * back and tick the box again after processing is exactly the step people forget,
 * and forgetting it means publishing a course without the free lesson they believed
 * they had offered. The reassurance line says what will happen instead of leaving
 * them guessing.
 */
export function LessonPublicPreviewToggle({
  courseID,
  revisionID,
  lessonID,
  allowPublicPreview,
  hasVideo,
  videoState,
  locale,
  labels,
  onChanged,
}: {
  courseID: string;
  revisionID: string;
  lessonID: string;
  allowPublicPreview: boolean;
  hasVideo: boolean;
  videoState?: string;
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
  onChanged: () => void | Promise<void>;
}) {
  const { allowed, saving, error, change } = useLessonPublicPreview({
    courseID, revisionID, lessonID, allowPublicPreview, locale, failedLabel: labels.publicPreviewFailed, onChanged,
  });
  const checkboxID = useId();
  const helpID = useId();

  const ready = isReadyState(videoState ?? "");

  return (
    <div className="rounded-md border border-border bg-background px-3 py-2">
      <div className="flex items-start gap-2">
        <input
          id={checkboxID}
          type="checkbox"
          checked={allowed}
          disabled={saving || !hasVideo}
          aria-describedby={helpID}
          onChange={(event) => void change(event.target.checked)}
          data-testid="lesson-public-preview-toggle"
          className="mt-0.5 size-4 shrink-0 rounded border-border text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        />
        <label
          htmlFor={checkboxID}
          className="font-display text-sm font-bold leading-snug text-foreground"
        >
          {labels.publicPreviewLabel}
        </label>
      </div>

      <p
        id={helpID}
        className="mt-1 text-xs leading-relaxed text-muted-foreground"
      >
        {labels.publicPreviewHelp}
      </p>

      {!hasVideo ? (
        <p
          className="mt-1 text-xs text-muted-foreground"
          data-testid="lesson-public-preview-needs-video"
        >
          {labels.publicPreviewNeedsVideo}
        </p>
      ) : null}

      {/* Saved intent against a video that is not finished yet. Stated plainly so the
          Instructor does not read the absence of a public player as a failure. */}
      {hasVideo && allowed && !ready ? (
        <p
          className="mt-1 text-xs text-muted-foreground"
          data-testid="lesson-public-preview-processing"
        >
          {labels.publicPreviewProcessing}
        </p>
      ) : null}

      {error ? (
        <p
          role="alert"
          className="mt-1 text-xs text-destructive"
          data-testid="lesson-public-preview-error"
        >
          {error}
        </p>
      ) : null}
    </div>
  );
}

/**
 * The one write path for a lesson's free-preview flag, shared by the lesson inspector's control and
 * the cover step's lesson list so both behave identically: optimistic for the control's own look,
 * reverted when the server refuses, and never sent without a session credential.
 */
function useLessonPublicPreview({
  courseID,
  revisionID,
  lessonID,
  allowPublicPreview,
  locale,
  failedLabel,
  onChanged,
}: {
  courseID: string;
  revisionID: string;
  lessonID: string;
  allowPublicPreview: boolean;
  locale: "ar" | "en";
  failedLabel: string;
  onChanged: () => void | Promise<void>;
}) {
  const [allowed, setAllowed] = useState(allowPublicPreview);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // The same flag is offered in two places (the inspector and the cover step); a change saved in one
  // reaches the other through the refreshed course, and the control follows it.
  useEffect(() => setAllowed(allowPublicPreview), [allowPublicPreview]);

  async function change(next: boolean) {
    if (saving) return;
    setError(null);
    setSaving(true);
    // Optimistic only for the control's own appearance. It is reverted on failure,
    // and nothing else on the page is told the flag changed until the server agrees.
    setAllowed(next);
    const csrf = currentCSRFToken();
    if (!csrf) {
      // No session credential, so nothing may be mutated. Reverting rather than
      // sending an unauthenticated write keeps the control honest about state.
      setAllowed(!next);
      setSaving(false);
      setError(failedLabel);
      return;
    }
    try {
      const updated = await setLessonPublicPreview({
        courseID,
        revisionID,
        lessonID,
        allow: next,
        locale,
        csrf,
      });
      setAllowed(Boolean(updated.allow_public_preview));
      await onChanged();
    } catch (cause) {
      setAllowed(!next);
      setError(describeApiError(cause, locale));
    } finally {
      setSaving(false);
    }
  }

  return { allowed, saving, error, change };
}

/**
 * One lesson in the cover step's free-preview list (the V3 prototype's screen 06). The same
 * decision as the inspector's control, drawn as a row: still a labelled checkbox — styled as the
 * prototype's switch — with the same help announced, the same video rule and the same write path.
 */
export function LessonPublicPreviewRow({
  courseID,
  revisionID,
  lessonID,
  lessonTitle,
  sectionTitle,
  allowPublicPreview,
  hasVideo,
  videoState,
  locale,
  labels,
  onChanged,
}: {
  courseID: string;
  revisionID: string;
  lessonID: string;
  lessonTitle: string;
  sectionTitle: string;
  allowPublicPreview: boolean;
  hasVideo: boolean;
  videoState?: string;
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
  onChanged: () => void | Promise<void>;
}) {
  const { allowed, saving, error, change } = useLessonPublicPreview({
    courseID, revisionID, lessonID, allowPublicPreview, locale, failedLabel: labels.publicPreviewFailed, onChanged,
  });
  const checkboxID = useId();
  const helpID = useId();
  const ready = isReadyState(videoState ?? "");

  return (
    <li className="py-2.5" data-testid={`free-preview-lesson-${lessonID}`}>
      <div className="flex items-center gap-3">
        <input
          id={checkboxID}
          type="checkbox"
          role="switch"
          checked={allowed}
          disabled={saving || !hasVideo}
          aria-describedby={helpID}
          onChange={(event) => void change(event.target.checked)}
          data-testid={`free-preview-toggle-${lessonID}`}
          className="relative h-6 w-10 shrink-0 cursor-pointer appearance-none rounded-full bg-gx-ink-300 transition-colors before:absolute before:start-0.5 before:top-0.5 before:size-5 before:rounded-full before:bg-white before:shadow before:transition-transform checked:bg-primary checked:before:translate-x-4 rtl:checked:before:-translate-x-4 disabled:cursor-not-allowed disabled:opacity-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary dark:bg-gx-ink-700"
        />
        <label htmlFor={checkboxID} className="min-w-0 flex-1 text-sm">
          <span className="font-semibold text-foreground"><bdi>{lessonTitle}</bdi></span>
          <span className="text-muted-foreground"> · <bdi>{sectionTitle}</bdi></span>
        </label>
      </div>
      {/* The list states the rule once above; each switch still announces it. */}
      <p id={helpID} className="sr-only">
        {labels.publicPreviewHelp}
      </p>
      {!hasVideo ? (
        <p className="mt-1 ps-[52px] text-xs text-muted-foreground">{labels.publicPreviewNeedsVideo}</p>
      ) : null}
      {hasVideo && allowed && !ready ? (
        <p className="mt-1 ps-[52px] text-xs text-muted-foreground">{labels.publicPreviewProcessing}</p>
      ) : null}
      {error ? (
        <p role="alert" className="mt-1 ps-[52px] text-xs text-destructive">
          {error}
        </p>
      ) : null}
    </li>
  );
}
