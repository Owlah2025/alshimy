import "server-only";

import { cache } from "react";
import { siteConfig, siteFromSettings, type PublicSettings, type SiteConfig } from "@/config/site";
import { apiOrigin } from "@/lib/identity/require-admin";

/** How long a page may show the settings it was rendered with, when nothing tells it they changed. */
const REVALIDATE_SECONDS = 60;

/**
 * The site's identity as the admins set it (`BR-G7`, FR-017). Read on the server and kept for a
 * minute; saving the settings drops the kept copy at once (`settings-actions.ts`). When the API does
 * not answer, the defaults of `src/config/site.ts` stand in, so a page never fails over its header.
 */
export const getSite = cache(async (): Promise<SiteConfig> => {
  try {
    const response = await fetch(`${apiOrigin()}/api/v1/site-settings`, {
      headers: { Accept: "application/json" },
      next: { revalidate: REVALIDATE_SECONDS },
      signal: AbortSignal.timeout(3_000),
    });
    if (!response.ok) return siteConfig;
    return siteFromSettings((await response.json()) as PublicSettings);
  } catch {
    return siteConfig;
  }
});
