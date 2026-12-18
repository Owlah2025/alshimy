import type { LearningStatus, LessonAvailability } from "@/lib/api/learning";

export type LessonPlaybackPlan = {
  mountPlayer: boolean;
  mountProgressReporter: boolean;
};

/**
 * Whether the Lesson page mounts a player at all. Only an active read of an available Lesson does:
 * the server refuses playback and progress for an unreleased or temporarily locked Lesson
 * (D-119 item 6), so mounting a player there could only ever fail in front of the Student.
 */
export function lessonPlaybackPlan(
  status: LearningStatus,
  availability: LessonAvailability = "available",
): LessonPlaybackPlan {
  const playable = status === "active" && availability === "available";
  return { mountPlayer: playable, mountProgressReporter: playable };
}
