"use client";

import * as React from "react";
import { humanCheckOnPage, type HumanCheck, type HumanCheckAction } from "@/lib/identity/human-check";

/**
 * The human check of one form. `box` goes to `WithHumanCheck`, around the button, and `send` wraps
 * the request, which gets the token of its own check. It starts at once, or when `begun` becomes true:
 * a page that anybody may only read asks Cloudflare nothing before the form is used.
 */
export function useHumanCheck(action: HumanCheckAction, begun = true) {
  const box = React.useRef<HTMLDivElement>(null);
  const check = React.useRef<HumanCheck | null>(null);

  React.useEffect(() => {
    const made = humanCheckOnPage(action, () => box.current);
    check.current = made;
    return () => made.close();
  }, [action]);
  React.useEffect(() => {
    if (begun) check.current?.prepare();
  }, [action, begun]);

  const send = React.useCallback(
    <T,>(request: (token: string) => Promise<T>): Promise<T> => check.current!.send(request),
    [],
  );
  return { box, send };
}

/**
 * The button of a form with the box of its check above it. The box takes no room until Cloudflare
 * has something to ask (FR-017): the check marks it with `data-asking` for as long as it does.
 */
export function WithHumanCheck({
  box,
  children,
}: {
  box: React.RefObject<HTMLDivElement>;
  children: React.ReactNode;
}) {
  return (
    <div>
      {/* No line height: Cloudflare's frame stands on a line of text and would leave room below it. */}
      <div ref={box} data-testid="human-check" className="leading-[0] data-[asking]:mb-5" />
      {children}
    </div>
  );
}
