/** Long enough to ask rarely, and far below the 30 minutes after which an unused session ends. */
export const quietMs = 5 * 60 * 1000;

/**
 * Tells the server that somebody is at work. Writing a long lesson sends nothing until it is saved,
 * and the session would end meanwhile. `ask` is called for a key or a press, at most once in
 * `quietMs`, and never without one: an abandoned page says nothing, so its session ends as before.
 */
export function atWork(ask: () => void, now: () => number): () => void {
  // Opening the page was a request itself.
  let last = now();
  return () => {
    if (now() - last < quietMs) return;
    last = now();
    ask();
  };
}
