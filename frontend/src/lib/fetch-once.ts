/** Fetches a thing once and keeps it. A call after a failure tries again. */
export function fetchOnce<T>(load: () => Promise<T>): { now: () => T | null; get: () => Promise<T> } {
  let kept: { value: T } | null = null;
  let onItsWay: Promise<T> | null = null;
  return {
    now: () => (kept ? kept.value : null),
    get: () => {
      onItsWay ??= load().then(
        (value) => {
          kept = { value };
          return value;
        },
        (error: unknown) => {
          onItsWay = null;
          throw error;
        },
      );
      return onItsWay;
    },
  };
}
