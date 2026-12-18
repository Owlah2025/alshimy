import type { DashboardCourseAccess } from "../../lib/api/learning";

export type OwnershipLabels = {
  ownershipFullCourse: string;
  ownershipSections: string;
  ownershipKeptOnly: string;
  ownershipSectionsHint: string;
};

export type CourseOwnership = {
  kind: "COURSE" | "SECTIONS" | "KEPT";
  label: string;
  /** Said only when the Student owns part of the Course: where the rest of it is. */
  hint?: string;
};

/**
 * What a My Learning card says the Student owns (D-119 item 4, P8).
 *
 * Only the server's answer is used: a card with no `access` (a payload from before P8) says
 * nothing rather than guessing "Full course". Counts are written with Western digits in both
 * languages, as every number in the product is.
 */
export function courseOwnership(access: DashboardCourseAccess | undefined, labels: OwnershipLabels): CourseOwnership | null {
  if (!access) return null;
  if (access.scope === "COURSE") return { kind: "COURSE", label: labels.ownershipFullCourse };
  if (access.owned_sections <= 0) return { kind: "KEPT", label: labels.ownershipKeptOnly };
  const label = labels.ownershipSections
    .replace("{owned}", String(access.owned_sections))
    .replace("{total}", String(access.total_sections));
  const hint = access.owned_sections < access.total_sections ? labels.ownershipSectionsHint : undefined;
  return { kind: "SECTIONS", label, hint };
}
