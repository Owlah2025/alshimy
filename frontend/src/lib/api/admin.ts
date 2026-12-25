import { authenticatedRequest } from "./http";
import { sessionCSRFToken } from "./identity";

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

/** One request to `/api/v1/admin/*`. A change carries the session's CSRF token. */
export async function adminRequest<T>(
  method: Method,
  path: string,
  options: { body?: unknown; version?: number; signal?: AbortSignal; keepalive?: boolean } = {},
): Promise<T> {
  const csrf = method === "GET" ? undefined : await sessionCSRFToken();
  return (await authenticatedRequest<T>(
    `/admin${path}`,
    method,
    csrf,
    options.body,
    options.signal,
    options.version,
    options.keepalive,
  )) as T;
}
