import type { Metadata } from "next";
import { GradingDesk } from "@/components/admin/grading/grading-desk";
import type { AttemptRows } from "@/lib/api/admin-attempts";
import { adminGet } from "@/lib/api/admin-server";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.grading.title };

/** `/admin/grading` and what is below it: the list of what waits stays while its attempts change. */
export default async function Layout({ children }: { children: React.ReactNode }) {
  return <GradingDesk initial={await adminGet<AttemptRows>("/grading")}>{children}</GradingDesk>;
}
