"use client";

import * as React from "react";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { strings } from "@/lib/strings";

/**
 * Asks before unsaved changes are left behind: `leave(action)` runs the action at once when nothing
 * is unsaved, and after a yes when something is. Closing the tab gets the browser's own question.
 */
export function useLeaveGuard() {
  const dirty = React.useRef(false);
  const [pending, setPending] = React.useState<(() => void) | null>(null);

  const setDirty = React.useCallback((value: boolean) => {
    dirty.current = value;
  }, []);
  React.useEffect(() => {
    const warn = (event: BeforeUnloadEvent) => {
      if (dirty.current) event.preventDefault();
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, []);

  const leave = React.useCallback((action: () => void) => {
    if (dirty.current) setPending(() => action);
    else action();
  }, []);

  const copy = strings.content.leave;
  const dialog = (
    <ConfirmDialog
      open={pending !== null}
      onOpenChange={(open) => {
        if (!open) setPending(null);
      }}
      title={copy.title}
      body={copy.body}
      confirmLabel={copy.confirm}
      cancelLabel={strings.content.cancel}
      onConfirm={() => {
        dirty.current = false;
        pending?.();
        setPending(null);
      }}
    />
  );
  return { setDirty, leave, dialog };
}
