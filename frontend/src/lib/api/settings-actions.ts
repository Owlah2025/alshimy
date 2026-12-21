"use server";

import { revalidatePath } from "next/cache";
import { requireAdmin } from "@/lib/identity/require-admin";

/** Makes every page read the site settings again, so a save shows on the next page load (US5). */
export async function refreshSiteSettings(): Promise<void> {
  await requireAdmin();
  revalidatePath("/", "layout");
}
