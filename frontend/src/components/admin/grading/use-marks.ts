"use client";

import * as React from "react";
import { gradingApi, type WholeAttempt } from "@/lib/api/admin-attempts";
import { MarkKeeper, type MarksView } from "@/lib/exams/marks";

/** The attempt and its marks, saved one after the other while the page is open, hidden and left (FR-038). */
export function useMarks(initial: WholeAttempt, onOvertaken: (whole: WholeAttempt) => void): { view: MarksView; keeper: MarkKeeper } {
  const { id } = initial;
  const [view, setView] = React.useState<MarksView | null>(null);
  const overtaken = React.useRef(onOvertaken);
  React.useEffect(() => {
    overtaken.current = onOvertaken;
  });
  const [keeper] = React.useState(
    () =>
      new MarkKeeper(initial, {
        score: (version, question, { points, comment }) => gradingApi.score(id, version, question, points, comment.trim() || null, true),
        release: (version, total) => gradingApi.release(id, version, total),
        read: () => gradingApi.read(id),
        after(ms, run) {
          const timer = window.setTimeout(run, ms);
          return () => window.clearTimeout(timer);
        },
        onView: setView,
        onOvertaken: (whole) => overtaken.current(whole),
      }),
  );

  React.useEffect(() => {
    // «رجوع» can bring an old copy of the page.
    void keeper.refresh().catch(() => undefined);
    const hide = () => {
      if (document.visibilityState === "hidden") void keeper.flush();
    };
    const leave = () => void keeper.flush();
    document.addEventListener("visibilitychange", hide);
    window.addEventListener("pagehide", leave);
    return () => {
      document.removeEventListener("visibilitychange", hide);
      window.removeEventListener("pagehide", leave);
      void keeper.flush();
    };
  }, [keeper]);

  return { view: view ?? keeper.current(), keeper };
}
