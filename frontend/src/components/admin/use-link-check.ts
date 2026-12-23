"use client";

import * as React from "react";
import { youTubeApi, type LinkCheck } from "@/lib/api/youtube";

const AFTER_LAST_KEY_MS = 500;

/**
 * What YouTube says about a link that was just typed or pasted (spec 004, FR-019). It informs and
 * stops nothing, so a refusal, a missing key or no answer is the same as not having asked: null. The
 * link a form opens with was looked at already and is not asked about.
 */
export function useLinkCheck(url: string): LinkCheck | null {
  const opened = React.useRef(url);
  const [answer, setAnswer] = React.useState<{ url: string; check: LinkCheck } | null>(null);
  React.useEffect(() => {
    const link = url.trim();
    if (link === "" || url === opened.current) return;
    let current = true;
    const timer = window.setTimeout(() => {
      youTubeApi.check(link).then(
        (check) => current && setAnswer({ url, check }),
        () => undefined,
      );
    }, AFTER_LAST_KEY_MS);
    return () => {
      current = false;
      window.clearTimeout(timer);
    };
  }, [url]);
  return answer?.url === url ? answer.check : null;
}
