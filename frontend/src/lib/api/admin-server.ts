import "server-only";

import { cookies } from "next/headers";
import { notFound } from "next/navigation";
import { apiRequest, requireAdmin } from "@/lib/identity/require-admin";

/**
 * Reads one admin resource while the page renders. The admin gate answers first, so a visitor who may
 * not be here is sent away before anything is read; a record that does not exist is the not-found
 * page.
 */
export async function adminGet<T>(path: string, query: Record<string, string | undefined> = {}): Promise<T> {
  await requireAdmin();
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) if (value) search.set(key, value);
  const cookieHeader = (await cookies())
    .getAll()
    .map((cookie) => `${cookie.name}=${cookie.value}`)
    .join("; ");
  const response = await apiRequest(`/admin${path}${search.size > 0 ? `?${search}` : ""}`, cookieHeader);
  if (response.status === 404) notFound();
  if (!response.ok) throw new Error(`The admin API answered ${response.status} for ${path}.`);
  return (await response.json()) as T;
}
