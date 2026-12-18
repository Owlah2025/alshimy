"use client";

import { useEffect, useState } from "react";
import type { CourseRevisionWire } from "@/lib/api/catalog";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { getMoveImpact, type LessonMoveImpact } from "@/lib/api/authoring";
import { describeMoveImpacts } from "./lesson-move-model";

/**
 * What publishing this draft's moves will do (D-119 item 9): each Lesson placed in a different
 * Section than the published Course, and how many Students keep it. Shown before publishing, so the
 * Instructor sees the consequence of a move while it can still be undone. Nothing is shown when the
 * draft moves nothing or the read fails: the publish itself does not depend on this preview.
 */
export function MoveImpactPanel({
  courseID,
  revision,
  locale,
  labels,
}: {
  courseID: string;
  revision: CourseRevisionWire;
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
}) {
  const [impacts, setImpacts] = useState<LessonMoveImpact[]>([]);
  const revisionID = revision.id;
  // Re-read whenever the placement of any Lesson changes — the only thing a move preview depends on.
  const version = (revision.sections ?? [])
    .map((section) => `${section.id}:${(section.lessons ?? []).map((lesson) => lesson.id).join(",")}`)
    .join("|");

  useEffect(() => {
    if (!revisionID) return;
    let cancelled = false;
    getMoveImpact({ courseID, revisionID, locale })
      .then((result) => {
        if (!cancelled) setImpacts(result);
      })
      .catch(() => {
        if (!cancelled) setImpacts([]);
      });
    return () => {
      cancelled = true;
    };
  }, [courseID, revisionID, version, locale]);

  const moves = describeMoveImpacts(impacts, revision.sections ?? [], locale);
  if (moves.length === 0) return null;
  return (
    <div className="rounded-lg border border-border bg-muted/30 p-3" data-testid="move-impact" role="status">
      <p className="font-display text-sm font-bold text-foreground">{labels.moveImpactTitle}</p>
      <ul className="mt-1 space-y-0.5">
        {moves.map((move) => (
          <li key={move.lessonID} className="text-xs text-muted-foreground" data-testid={`move-impact-${move.lessonID}`}>
            <bdi className="font-semibold text-foreground">{move.title}</bdi>
            {" · "}
            {labels.moveImpactKept.replace("{count}", String(move.keptForStudents))}
          </li>
        ))}
      </ul>
    </div>
  );
}
