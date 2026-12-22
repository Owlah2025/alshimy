import "server-only";

import { cache } from "react";
import { notFound } from "next/navigation";
import { apiOrigin } from "@/lib/identity/require-admin";

/** How long a page waits for its content before it answers with the error state. */
const LIMIT_MS = 3_000;

/**
 * Reads public content while a page renders (`contracts/http-api.md` of spec 003). The answer is never
 * stored, so a record an admin hides is gone on the next load (FR-004); the title and the body of one
 * page share one read. A record that is missing or not public is the "not found" page with status 404,
 * and any other failure is thrown, for the error state with status 500 (research R4).
 *
 * No cookie is sent: what is public does not depend on who asks (FR-039).
 */
export const publicRead = cache(async (path: string): Promise<unknown> => {
  const response = await fetch(`${apiOrigin()}/api/v1${path}`, {
    headers: { Accept: "application/json" },
    cache: "no-store",
    signal: AbortSignal.timeout(LIMIT_MS),
  });
  if (response.status === 404) notFound();
  if (!response.ok) throw new Error(`The API answered ${response.status} to a public page.`);
  return response.json();
});
