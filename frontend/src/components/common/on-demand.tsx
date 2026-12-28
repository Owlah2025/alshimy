"use client";

import * as React from "react";
import { fetchOnce } from "@/lib/fetch-once";

type Opens = { open: boolean; onOpenChange: (open: boolean) => void };

/** Safari has no idle callback. */
function whenIdle(work: () => void): () => void {
  if (typeof window.requestIdleCallback === "function") {
    const id = window.requestIdleCallback(work, { timeout: 3000 });
    return () => window.cancelIdleCallback(id);
  }
  const id = window.setTimeout(work, 1000);
  return () => window.clearTimeout(id);
}

/**
 * A dialog that only a press opens. Its code is not part of the first load of the page: the browser fetches it in the quiet
 * after that, so the press finds it there. When it cannot be fetched, the dialog counts as closed again, and the next press
 * tries once more. A page without JavaScript never had it.
 */
export function onDemand<P extends Opens>(load: () => Promise<React.ComponentType<P>>): React.ComponentType<P> {
  const part = fetchOnce(load);
  return function OnDemand(props: P) {
    const { open, onOpenChange } = props;
    const [Dialog, setDialog] = React.useState(part.now);

    React.useEffect(() => {
      if (Dialog) return;
      let gone = false;
      const fetch = () =>
        void part.get().then(
          (found) => {
            if (!gone) setDialog(() => found);
          },
          () => {
            if (!gone && open) onOpenChange(false);
          },
        );
      let cancel: (() => void) | null = null;
      if (open) fetch();
      else cancel = whenIdle(fetch);
      return () => {
        gone = true;
        cancel?.();
      };
    }, [Dialog, open, onOpenChange]);

    return Dialog ? <Dialog {...props} /> : null;
  };
}
