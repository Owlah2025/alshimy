"use client";

import * as React from "react";
import type { Exam } from "@/lib/api/admin-exams";

/**
 * The exam as the server last had it. Changes go one after the other, each with the version that the one before it left: the
 * settings are saved by themselves, and two of them in a row are no conflict between two admins.
 */
export function useExam(initial: Exam) {
  const [exam, setExam] = React.useState(initial);
  const latest = React.useRef(initial);
  const line = React.useRef<Promise<unknown>>(Promise.resolve());

  const act = React.useCallback((change: (exam: Exam) => Promise<Exam>): Promise<Exam> => {
    const answer = line.current.then(async () => {
      latest.current = await change(latest.current);
      setExam(latest.current);
      return latest.current;
    });
    line.current = answer.catch(() => undefined);
    return answer;
  }, []);

  return { exam, act };
}
