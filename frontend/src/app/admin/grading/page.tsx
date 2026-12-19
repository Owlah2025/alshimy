import type { Metadata } from "next";
import { ComingSoon } from "@/components/layout/coming-soon";
import { strings } from "@/lib/strings";

const title = strings.admin.items.grading;

export const metadata: Metadata = { title };

/** `/admin/grading`: a coming-soon page in 001 (`contracts/ui-routes.md`). */
export default function Page() {
  return <ComingSoon title={title} variant="admin" />;
}
