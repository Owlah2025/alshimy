import "server-only";

import { notFound } from "next/navigation";
import { adminRead, gatedRead } from "@/lib/identity/require-admin";
import type { WholeAttempt } from "./admin-attempts";
import type { OwnSession } from "./identity";

/**
 * Reads one admin resource while the page renders. A visitor the API refuses is sent away; a record
 * that does not exist is the not-found page.
 */
export async function adminGet<T>(path: string, query: Record<string, string | undefined> = {}): Promise<T> {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) if (value) search.set(key, value);
  const response = await adminRead(`${path}${search.size > 0 ? `?${search}` : ""}`);
  if (response.status === 404) notFound();
  return (await response.json()) as T;
}

/** Where the signed-in admin's own account is open (`specs/009-deployment/contracts/http-api.md`). */
export async function ownSessions(): Promise<OwnSession[]> {
  const response = await gatedRead("/sessions");
  return ((await response.json()) as { data: OwnSession[] }).data;
}

/** An attempt with everything in it, or until when it runs at the latest (spec 007). */
export async function readAttempt(id: string): Promise<WholeAttempt | { ends_at: string }> {
  const response = await gatedRead(`/admin/attempts/${encodeURIComponent(id)}`, { conflicts: true });
  if (response.status === 404) notFound();
  return (await response.json()) as WholeAttempt | { ends_at: string };
}
