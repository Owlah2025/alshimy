"use client";

import * as React from "react";
import { attemptsApi, type MyExam } from "@/lib/api/attempts";
import { ProblemError } from "@/lib/api/problem";
import { accountMark } from "@/lib/identity/account-mark";
import { clearSession, subscribeToSession } from "@/lib/identity/session";

/** The cards of one page ask once. A page that is opened later asks again: an exam may have been taken in between. */
const SHARED = 3000;
let asked: { mark: string; at: number; answer: Promise<MyExam[]> } | null = null;

function myExams(mark: string): Promise<MyExam[]> {
  const now = performance.now();
  if (asked?.mark !== mark || now - asked.at > SHARED) asked = { mark, at: now, answer: attemptsApi.mine() };
  return asked.answer;
}

/**
 * The exams of this student, for the cards of the public pages, or null. Only a browser with the mark of a student asks
 * (research R6), so a visitor sends nothing. Without an answer a card stays as everybody sees it.
 */
export function useMyExams(): MyExam[] | null {
  const mark = React.useSyncExternalStore(subscribeToSession, accountMark, () => null);
  const [known, setKnown] = React.useState<{ mark: string; exams: MyExam[] } | null>(null);
  React.useEffect(() => {
    if (mark === null) return;
    let left = false;
    myExams(mark).then(
      (exams) => {
        if (!left) setKnown({ mark, exams });
      },
      (error) => {
        if (!left && error instanceof ProblemError && error.problem.status === 401) clearSession();
      },
    );
    return () => {
      left = true;
    };
  }, [mark]);
  return known !== null && known.mark === mark ? known.exams : null;
}
