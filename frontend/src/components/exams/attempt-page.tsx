"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { useBarsAgain } from "@/components/layout/bars";
import { NotFoundContent } from "@/components/public/not-found-content";
import { PageMain } from "@/components/public/page-main";
import { attemptsApi, type Attempt, type GradedAttempt, type Paper, type WaitingAttempt } from "@/lib/api/attempts";
import { ProblemError } from "@/lib/api/problem";
import { askUntilAnswered } from "@/lib/exams/ask-again";
import { createCountdown } from "@/lib/exams/countdown";
import { createPaperOpener, paperBox } from "@/lib/exams/paper-box";
import { createPaperStore, type PaperStore } from "@/lib/exams/paper-store";
import { onLeavingAccount } from "@/lib/identity/account-mark";
import { clearSession } from "@/lib/identity/session";
import { useSessionResolution, useSessionView } from "@/lib/identity/use-session";
import { strings } from "@/lib/strings";
import { AttemptHeader } from "./attempt-header";
import { GradedResult, WaitingResult } from "./attempt-result";
import { RunningPaper, Said, sendOf, wayBack } from "./running-paper";

const words = strings.attempt;
const openPaper = createPaperOpener(attemptsApi.open);

type Shown =
  | { kind: "opening" }
  | { kind: "missing" }
  | { kind: "paper"; paper: Paper; store: PaperStore; moved: boolean }
  | { kind: "submitted"; attempt: WaitingAttempt | GradedAttempt; dropped: boolean; moved: boolean };

/** What the page asks for next: how the attempt stands, or, for «كمّل هنا», its paper at once. `dropped` is told with the result. */
type Asked = { round: number; paper: boolean; dropped: boolean; moved: boolean };

/**
 * `/me/attempts/{id}` (Exam artboard; `contracts/ui-routes.md`). The server sends only a frame, the same for everybody, and this
 * asks for the rest. Without an answer it asks again by itself, and never says "signed out" or "not found" for that.
 */
export function AttemptPage({ id }: { id: string }) {
  const router = useRouter();
  const resolution = useSessionResolution();
  const session = useSessionView();
  const [shown, setShown] = React.useState<Shown>({ kind: "opening" });
  const [asked, setAsked] = React.useState<Asked>({ round: 0, paper: false, dropped: false, moved: false });
  const student = resolution === "AUTHENTICATED" && session?.role === "STUDENT";

  React.useEffect(() => {
    // Whoever is signed out is led to sign in by the guard of the site.
    if (resolution === "AUTHENTICATED" && session?.role === "ADMIN") router.replace("/admin");
  }, [resolution, session?.role, router]);

  React.useEffect(() => {
    if (!student) return;
    const left = new AbortController();
    let store: PaperStore | null = null;
    const submitted = (attempt: Attempt | null, dropped: boolean) => {
      if (attempt && attempt.state !== "running") setShown({ kind: "submitted", attempt, dropped, moved: true });
      else setAsked(({ round }) => ({ round: round + 1, paper: false, dropped, moved: true }));
    };
    const open = async () => {
      if (!asked.paper) {
        const attempt = await askUntilAnswered(() => attemptsApi.read(id), left.signal);
        left.signal.throwIfAborted();
        if (attempt.state !== "running") return setShown({ kind: "submitted", attempt, dropped: asked.dropped, moved: asked.moved });
      }
      const countdown = createCountdown();
      let at = 0;
      const { paper, typed } = await askUntilAnswered(() => {
        at = countdown.now();
        return openPaper(id);
      }, left.signal);
      left.signal.throwIfAborted();
      countdown.told(paper.remaining_ms, at);
      const box = paperBox(id);
      const opened = createPaperStore({ paper, typed, countdown, send: sendOf(id), keep: (answers) => box.keep(paper.holder, answers) });
      store = opened;
      opened.subscribe(() => {
        const { phase, attempt, dropped } = opened.view();
        if (left.signal.aborted) return;
        if (phase === "over") submitted(attempt, dropped);
        else if (phase === "signed-out") clearSession();
      });
      setShown({ kind: "paper", paper, store: opened, moved: asked.moved });
    };
    open().catch((error: unknown) => {
      if (left.signal.aborted) return;
      const { status, code } = error instanceof ProblemError ? error.problem : { status: 0, code: "" };
      // It ended between the two questions.
      if (code === "SUBMITTED") submitted(null, false);
      else if (status === 401) clearSession();
      else setShown({ kind: "missing" });
    });
    // Another tab signed out, or somebody else in: nothing of the account is sent or kept from here.
    const offLeaving = onLeavingAccount(() => store?.close());
    return () => {
      left.abort();
      offLeaving();
      store?.close();
    };
  }, [id, student, asked]);

  if (shown.kind === "missing") return <NotFoundContent />;
  if (shown.kind === "paper") {
    return (
      <RunningPaper
        key={shown.paper.holder}
        paper={shown.paper}
        store={shown.store}
        moved={shown.moved}
        onTakeBack={() => {
          setShown({ kind: "opening" });
          setAsked(({ round }) => ({ round: round + 1, paper: true, dropped: false, moved: true }));
        }}
      />
    );
  }
  if (shown.kind === "submitted") return <SubmittedAttempt attempt={shown.attempt} dropped={shown.dropped} moved={shown.moved} />;
  return (
    <>
      <AttemptHeader back="/me" backLabel={words.toAccount} title={words.title} />
      <PageMain className="pt-4 lg:max-w-[768px] lg:pt-6">
        <Said title={words.opening} quiet />
      </PageMain>
    </>
  );
}

/** `moved`: the paper was here a moment ago, so the result takes the focus. */
function SubmittedAttempt({ attempt, dropped, moved }: { attempt: WaitingAttempt | GradedAttempt; dropped: boolean; moved: boolean }) {
  const heading = React.useRef<HTMLHeadingElement>(null);
  useBarsAgain();
  React.useEffect(() => {
    if (!moved) return;
    window.scrollTo(0, 0);
    heading.current?.focus({ preventScroll: true });
  }, [moved]);
  return (
    <>
      <AttemptHeader {...wayBack(attempt.series)} title={strings.exams.heading(attempt.series.title)} />
      <PageMain className="pt-4 lg:max-w-[768px] lg:pt-6">
        {attempt.state === "waiting" ? (
          <WaitingResult attempt={attempt} dropped={dropped} heading={heading} />
        ) : (
          <GradedResult attempt={attempt} dropped={dropped} heading={heading} />
        )}
      </PageMain>
    </>
  );
}
