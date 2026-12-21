import { currentCSRFToken, setSession } from "../identity/session";
import { authenticatedRequest } from "./http";
import { getSession } from "./identity";

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

/**
 * One request to `/api/v1/admin/*`. A change carries the session's CSRF token; when the page has
 * just loaded and does not hold it yet, the session is read first.
 */
export async function adminRequest<T>(
  method: Method,
  path: string,
  options: { body?: unknown; version?: number; signal?: AbortSignal } = {},
): Promise<T> {
  let csrf: string | undefined;
  if (method !== "GET") {
    csrf = currentCSRFToken() ?? undefined;
    if (!csrf) {
      const session = await getSession();
      setSession(session);
      csrf = session.csrf_token;
    }
  }
  return (await authenticatedRequest<T>(
    `/admin${path}`,
    method,
    csrf,
    options.body,
    options.signal,
    options.version,
  )) as T;
}
