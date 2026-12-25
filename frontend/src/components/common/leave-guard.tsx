"use client";

import * as React from "react";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { strings } from "@/lib/strings";

type Words = { title: string; body: string; confirm: string; cancel: string };

const unsavedChanges: Words = { ...strings.content.leave, cancel: strings.content.cancel };

/** The link of this site that a click would follow in this tab, unless it stays on the page. */
function linkOf(event: MouseEvent): HTMLAnchorElement | null {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return null;
  const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>("a[href]") : null;
  if (!link || (link.target !== "" && link.target !== "_self") || link.origin !== window.location.origin) return null;
  return link.pathname === window.location.pathname && link.search === window.location.search ? null : link;
}

/**
 * Asks before unsaved changes are left behind: `leave(action)` runs the action at once when nothing
 * is unsaved, and after a yes when something is. Closing the tab gets the browser's own question.
 * With `links`, the links around the form ask too: they change the page without closing it.
 */
export function useLeaveGuard(words: Words = unsavedChanges, { links = false } = {}) {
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

  React.useEffect(() => {
    if (!links) return;
    const ask = (event: MouseEvent) => {
      const link = dirty.current ? linkOf(event) : null;
      if (!link) return;
      event.preventDefault();
      event.stopPropagation();
      // After the yes the link is pressed again, so it does whatever it does.
      leave(() => link.click());
    };
    // Before the link's own handlers.
    document.addEventListener("click", ask, true);
    return () => document.removeEventListener("click", ask, true);
  }, [links, leave]);

  const dialog = (
    <ConfirmDialog
      open={pending !== null}
      onOpenChange={(open) => {
        if (!open) setPending(null);
      }}
      title={words.title}
      body={words.body}
      confirmLabel={words.confirm}
      cancelLabel={words.cancel}
      onConfirm={() => {
        dirty.current = false;
        pending?.();
        setPending(null);
      }}
    />
  );
  return { setDirty, leave, dialog };
}
