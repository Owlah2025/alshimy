"use client";

import * as React from "react";

/**
 * Runs one request at a time for a form or a list: `busy` while it runs, `error` when it failed.
 * A second press while one is running does nothing, so a save cannot be sent twice.
 */
export function useAction() {
  const running = React.useRef(false);
  const [busy, setBusy] = React.useState(false);
  const [error, setError] = React.useState<unknown>(null);

  const run = React.useCallback(async (action: () => Promise<void>) => {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setError(null);
    try {
      await action();
    } catch (failure) {
      setError(failure);
    } finally {
      running.current = false;
      setBusy(false);
    }
  }, []);

  return { busy, error, setError, run };
}
