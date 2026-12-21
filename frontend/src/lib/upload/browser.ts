import { adminRequest } from "../api/admin";
import type { UploadDeps } from "./upload";

/** The browser's side of an upload: the admin API, storage over XHR (for progress), and waiting. */
export function browserUploadDeps(): UploadDeps {
  return {
    request: adminRequest,
    putPart: (url, body, onSent, signal) =>
      new Promise((resolve, reject) => {
        const xhr = new XMLHttpRequest();
        const abort = () => xhr.abort();
        const settle = (finish: () => void) => {
          signal.removeEventListener("abort", abort);
          finish();
        };
        xhr.open("PUT", url);
        // A connection that hangs without an error counts as dropped: 8 MB in five minutes is far
        // below any line that can finish a recording.
        xhr.timeout = 5 * 60_000;
        xhr.upload.onprogress = (event) => onSent(event.loaded);
        xhr.onload = () =>
          settle(() =>
            xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(`storage answered ${xhr.status}`)),
          );
        xhr.onerror = () => settle(() => reject(new Error("the connection dropped")));
        xhr.ontimeout = () => settle(() => reject(new Error("the connection stalled")));
        xhr.onabort = () => settle(() => reject(signal.reason ?? new Error("stopped")));
        signal.addEventListener("abort", abort);
        xhr.send(body);
      }),
    // The wait ends early when the device comes back online, so a resume is immediate.
    sleep: (ms, signal) =>
      new Promise((resolve, reject) => {
        const finish = () => {
          window.clearTimeout(timer);
          window.removeEventListener("online", finish);
          signal.removeEventListener("abort", finish);
          if (signal.aborted) reject(signal.reason);
          else resolve();
        };
        const timer = window.setTimeout(finish, ms);
        window.addEventListener("online", finish);
        signal.addEventListener("abort", finish);
      }),
    memory: {
      // Storage can be blocked or full; then a closed tab starts over, and nothing else changes.
      getItem: (key) => attempt(() => window.localStorage.getItem(key)) ?? null,
      setItem: (key, value) => void attempt(() => window.localStorage.setItem(key, value)),
      removeItem: (key) => void attempt(() => window.localStorage.removeItem(key)),
    },
    newID: () => crypto.randomUUID(),
  };
}

function attempt<T>(action: () => T): T | undefined {
  try {
    return action();
  } catch {
    return undefined;
  }
}
