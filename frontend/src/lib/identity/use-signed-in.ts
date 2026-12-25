"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { getSession } from "../api/identity";
import { ProblemError } from "../api/problem";
import { hasAccountMark } from "./account-mark";
import { enter } from "./enter";
import { postAuthenticationDestination, safeReturnTo } from "./return-to";
import { clearSession, getSessionResolution, getSessionView, setSession } from "./session";

/**
 * Whoever is signed in already goes on at once from «حساب جديد» and «تسجيل الدخول». Asked is only in a browser with the mark
 * of a student (research R6): for everybody else the answer is no, and the question costs what the whole site shares.
 */
export function useGoOnWhenSignedIn(): void {
  const router = useRouter();
  React.useEffect(() => {
    let left = false;
    const goOn = () => {
      const session = getSessionView();
      if (left || !session) return;
      const requested = safeReturnTo(new URLSearchParams(window.location.search).get("returnTo"));
      enter(postAuthenticationDestination(session.role, requested, session.password_change_required), router);
    };
    if (getSessionResolution() === "AUTHENTICATED") goOn();
    else if (hasAccountMark()) {
      getSession().then((session) => {
        if (left || getSessionResolution() === "AUTHENTICATED") return;
        setSession(session);
        goOn();
      }, (error) => {
        // Signed out for the API: the mark goes (research R6). Anything else leaves it, and somebody signs in here.
        const signedOut = error instanceof ProblemError && error.problem.status === 401;
        if (signedOut && getSessionResolution() === "UNRESOLVED") clearSession();
      });
    }
    return () => {
      left = true;
    };
  }, [router]);
}
