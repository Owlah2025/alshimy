import "server-only";

import { notFound } from "next/navigation";
import { adminRead } from "@/lib/identity/require-admin";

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
