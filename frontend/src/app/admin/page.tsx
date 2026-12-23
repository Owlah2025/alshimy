import { redirect } from "next/navigation";
import { requireAdmin } from "@/lib/identity/require-admin";

/**
 * `/admin` leads to السلاسل والدروس until 006 builds the dashboard (spec 009, FR-010). The gate comes
 * first, so that a visitor who is sent to sign in carries the page they asked for.
 */
export default async function Page() {
  await requireAdmin();
  redirect("/admin/series");
}
