import "server-only";

import { cache } from "react";
import { siteConfig, siteFromSettings, type PublicSettings, type SiteConfig } from "@/config/site";
import { apiOrigin } from "@/lib/identity/require-admin";

/** How long a page may show the settings it was rendered with, when nothing tells it they changed. */
const REVALIDATE_SECONDS = 60;

/** The answer also has an address of the environment, which no admin writes. */
type Answer = PublicSettings & { contact_email: string | null };

const readSettings = cache(async (): Promise<Answer | null> => {
  try {
    const response = await fetch(`${apiOrigin()}/api/v1/site-settings`, {
      headers: { Accept: "application/json" },
      next: { revalidate: REVALIDATE_SECONDS },
      signal: AbortSignal.timeout(3_000),
    });
    return response.ok ? ((await response.json()) as Answer) : null;
  } catch {
    return null;
  }
});

/**
 * The site's identity as the admins set it (`BR-G7`, FR-017). Read on the server and kept for a
 * minute; saving the settings drops the kept copy at once (`settings-actions.ts`). When the API does
 * not answer, the defaults of `src/config/site.ts` stand in, so a page never fails over its header.
 */
export async function getSite(): Promise<SiteConfig> {
  const settings = await readSettings();
  return settings ? siteFromSettings(settings) : siteConfig;
}

/**
 * The address visitors can write to, or null. Not in `SiteConfig`: every page sends that to the browser,
 * and this belongs in the text of «الخصوصية» alone.
 */
export async function getContactEmail(): Promise<string | null> {
  return (await readSettings())?.contact_email || null;
}
