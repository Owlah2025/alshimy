import { AttemptSheet } from "@/components/admin/grading/attempt-sheet";
import type { AttemptRows, WholeAttempt } from "@/lib/api/admin-attempts";
import { adminGet } from "@/lib/api/admin-server";

/** `/admin/grading`: beside the list stands the attempt that waits the longest. A phone shows the list alone (D24). */
export default async function Page() {
  const { data } = await adminGet<AttemptRows>("/grading");
  const first = data.at(0);
  if (!first) return null;
  const whole = await adminGet<WholeAttempt>(`/attempts/${first.id}`);
  return <AttemptSheet key={whole.id} initial={whole} />;
}
