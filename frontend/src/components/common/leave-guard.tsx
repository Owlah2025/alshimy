"use client";

import * as React from "react";
import { confirmLeave, registerLeaveGuard } from "@/lib/navigation/leave-guard";

let clickListeners = 0;

/**
 * Links are asked about before the router sees them: a capturing listener on the document runs
 * before React's root listener, so a declined navigation never starts. Modified clicks (new tab,
 * new window, download) leave this page running and are not asked about.
 */
function onDocumentClick(event: MouseEvent): void {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  const anchor = (event.target as Element | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
  if (!anchor || (anchor.target && anchor.target !== "_self") || anchor.hasAttribute("download")) return;
  const url = new URL(anchor.href, window.location.href);
  if (url.origin !== window.location.origin) return;
  if (confirmLeave(url.pathname)) return;
  event.preventDefault();
  event.stopPropagation();
}

/** While `active`, leaving `scope` inside the product asks `message` first. */
export function useLeaveGuard(active: boolean, scope: () => string, message: () => string): void {
  const scopeRef = React.useRef(scope);
  const messageRef = React.useRef(message);
  scopeRef.current = scope;
  messageRef.current = message;
  React.useEffect(() => {
    if (!active) return;
    const unregister = registerLeaveGuard({ scope: () => scopeRef.current(), message: () => messageRef.current() });
    if (clickListeners++ === 0) document.addEventListener("click", onDocumentClick, true);
    return () => {
      unregister();
      if (--clickListeners === 0) document.removeEventListener("click", onDocumentClick, true);
    };
  }, [active]);
}
