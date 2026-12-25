import { adminRequest } from "../api/admin";
import { sha256OfBlob } from "./sha256";
import type { UploadDeps } from "./upload";

/**
 * The browser's side of an upload: the admin API, storage over XHR (for progress), and waiting.
 * `digest` is handed in by whoever has a thread to spare for it; without one the page takes it.
 */
export function browserUploadDeps(digest: UploadDeps["digest"] = sha256OfBlob): UploadDeps {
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
        xhr.upload.onprogress = (event) => onSent(event.loaded);
        xhr.onload = () =>
          settle(() =>
            xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new Error(`storage answered ${xhr.status}`)),
          );
        xhr.onerror = () => settle(() => reject(new Error("the connection dropped")));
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
    after: (ms, run) => {
      const timer = window.setTimeout(run, ms);
      return () => window.clearTimeout(timer);
    },
    digest,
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
