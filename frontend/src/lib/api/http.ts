import { isProblem, ProblemError } from "./problem";

const apiBase = "/api/v1";

/** The site is Arabic only, so every request asks for Arabic problem details. */
const language = "ar";

type AnonymousBrowser = { csrf_token: string; human_check: { site_key: string }; email_until?: string | null };

let anonymousBrowser: AnonymousBrowser | null = null;
let bootstrapRequest: Promise<AnonymousBrowser> | null = null;

export async function ensureAnonymousBrowser(): Promise<string> {
  return (await bootstrap()).csrf_token;
}

/** The public key the human check is made with. It comes from the API, which holds the secret one. */
export async function humanCheckSiteKey(): Promise<string> {
  return (await bootstrap()).human_check.site_key;
}

/** From when codes are sent again, or null while they are: the day's emails can be used up (spec 007, D3). */
export async function emailUntil(): Promise<string | null> {
  return (await bootstrap()).email_until ?? null;
}

let serverAhead = 0;

/** The time of the server, to the second, as its last answer had it: a phone's own clock can be minutes off. */
export function serverNow(): number {
  return Date.now() + serverAhead;
}

async function bootstrap(): Promise<AnonymousBrowser> {
  if (anonymousBrowser) return anonymousBrowser;
  if (!bootstrapRequest) {
    bootstrapRequest = fetch(`${apiBase}/session/bootstrap`, {
      method: "GET",
      credentials: "same-origin",
      cache: "no-store",
      headers: { Accept: "application/json, application/problem+json" },
    })
      .then(readJSONResponse<AnonymousBrowser>)
      .then((body) => {
        anonymousBrowser = body;
        return body;
      })
      .finally(() => {
        bootstrapRequest = null;
      });
  }
  return bootstrapRequest;
}

function invalidateAnonymousBrowser(): void {
  anonymousBrowser = null;
  bootstrapRequest = null;
}

export async function getJSON<T>(path: string): Promise<T> {
  await ensureAnonymousBrowser();
  const response = await fetch(`${apiBase}${path}`, {
    method: "GET",
    credentials: "same-origin",
    cache: "no-store",
    headers: {
      Accept: "application/json, application/problem+json",
      "Accept-Language": language,
    },
  });
  return readJSONResponse<T>(response);
}

/**
 * Sends a form that needs no account. `humanCheck` is the token of the check, for the forms that ask
 * for one. The one repeat, after an old form token, may carry it again: the server looks at the form
 * token first, so the check was not used.
 */
export async function postJSON<T>(path: string, body: unknown, humanCheck?: string): Promise<T> {
  let csrf = await ensureAnonymousBrowser();
  for (let attempt = 0; attempt < 2; attempt += 1) {
    const response = await fetch(`${apiBase}${path}`, {
      method: "POST",
      credentials: "same-origin",
      cache: "no-store",
      headers: {
        Accept: "application/json, application/problem+json",
        "Accept-Language": language,
        "Content-Type": "application/json",
        "X-CSRF-Token": csrf,
        ...(humanCheck === undefined ? {} : { "X-Human-Check": humanCheck }),
      },
      body: JSON.stringify(body),
    });

    if (response.status === 403) {
      const problem = await response.clone().json().catch(() => null);
      if (problem?.code === "CSRF_VALIDATION_FAILED" && attempt === 0) {
        invalidateAnonymousBrowser();
        csrf = await ensureAnonymousBrowser();
        continue;
      }
    }
    return readJSONResponse<T>(response);
  }
  throw new Error("unreachable");
}

/**
 * Calls a cookie-authenticated route.
 *
 * Unlike the anonymous helpers, this never bootstraps anonymous admission: an
 * authenticated call either carries usable session authority or must fail so
 * the caller can recover. `csrf` is the in-memory session token and is required
 * for every state-changing method. A `204` resolves to null.
 *
 */
export async function authenticatedRequest<T>(
  path: string,
  method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE",
  csrf?: string,
  body?: unknown,
  /** Aborts the request; a resumable upload passes its stop signal so no run waits on the network. */
  signal?: AbortSignal,
  /** The version the caller loaded: sent as `If-Match`, so a stale save is refused (spec 002, FR-010). */
  version?: number,
  /** Lets the request outlive the page, for what is saved while it closes. */
  keepalive = false,
): Promise<T | null> {
  const headers: Record<string, string> = {
    Accept: "application/json, application/problem+json",
    "Accept-Language": language,
  };
  if (csrf) headers["X-CSRF-Token"] = csrf;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (version !== undefined) headers["If-Match"] = String(version);

  const response = await fetch(`${apiBase}${path}`, {
    method,
    credentials: "same-origin",
    cache: "no-store",
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
    // Only abortable callers add a signal; every other request keeps its exact options.
    ...(signal ? { signal } : {}),
    ...(keepalive ? { keepalive } : {}),
  });

  if (response.status === 204) return null;
  return readJSONResponse<T>(response);
}

export async function readJSONResponse<T>(response: Response): Promise<T> {
  const answeredAt = Date.parse(response.headers.get("Date") ?? "");
  if (!Number.isNaN(answeredAt)) serverAhead = answeredAt - Date.now();
  const body: unknown = await response.json().catch(() => null);
  if (response.ok) return body as T;
  if (isProblem(body)) throw new ProblemError(body, secondsOf(response.headers.get("Retry-After")));
  throw new Error("The server returned an unreadable response.");
}

function secondsOf(retryAfter: string | null): number | null {
  return retryAfter !== null && /^\d+$/.test(retryAfter) ? Number(retryAfter) : null;
}
