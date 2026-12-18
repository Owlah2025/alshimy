import type { LessonReleaseState } from "@/lib/api/catalog";
import { ProblemError } from "../../lib/api/problem";

/**
 * What the Instructor can do to one Lesson's release state from where it stands (D-119 item 6).
 *
 * Offered, not decided: the server re-checks every change under the Course lock and refuses the
 * ones the client cannot see — holding back a Lesson Students were already served, or locking one
 * Students were never served. These are the only moves that can ever succeed.
 */
export type LessonReleaseAction = {
  to: LessonReleaseState;
  kind: "release" | "hold" | "lock" | "unlock";
};

export function lessonReleaseActions(state: LessonReleaseState | undefined): LessonReleaseAction[] {
  switch (state ?? "RELEASED") {
    case "UNRELEASED":
      return [{ to: "RELEASED", kind: "release" }];
    case "LOCKED":
      return [{ to: "RELEASED", kind: "unlock" }];
    default:
      return [
        { to: "LOCKED", kind: "lock" },
        { to: "UNRELEASED", kind: "hold" },
      ];
  }
}

export type LessonReleaseRefusal = "releaseRefusedServed" | "releaseRefusedNotLive" | "releaseRefusedNotReleased";

/** The server's refusal, by violation code, as the localized sentence that explains it. */
export function lessonReleaseRefusal(error: unknown): LessonReleaseRefusal | null {
  if (!(error instanceof ProblemError)) return null;
  for (const violation of error.problem.errors ?? []) {
    switch (violation.code) {
      case "LESSON_ALREADY_RELEASED":
        return "releaseRefusedServed";
      case "LESSON_NOT_LIVE":
        return "releaseRefusedNotLive";
      case "LESSON_NOT_RELEASED":
        return "releaseRefusedNotReleased";
    }
  }
  return null;
}
