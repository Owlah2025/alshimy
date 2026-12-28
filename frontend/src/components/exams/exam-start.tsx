"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { NameForm } from "@/components/account/name-form";
import { useSignOut } from "@/components/layout/sign-out-button";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { attemptsApi, type MyExam } from "@/lib/api/attempts";
import { readProfile, type StudentProfile } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import type { PublicExam } from "@/lib/api/public-types";
import { askUntilAnswered } from "@/lib/exams/ask-again";
import { standingLine } from "@/lib/exams/standing";
import { onePress } from "@/lib/identity/email-code";
import { withReturnTo } from "@/lib/identity/return-to";
import { askWhoIsSignedIn } from "@/lib/identity/session-question";
import { clearSession } from "@/lib/identity/session";
import { signInPath } from "@/lib/identity/surface-access";
import { useSessionResolution, useSessionView } from "@/lib/identity/use-session";
import { attemptHref, examHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";

const words = strings.attempt;
type Refusal = keyof typeof words.refused;
const isRefusal = (code: string): code is Refusal => code in words.refused;

/** What a student can do with an exam now (D12, FR-025, FR-026). The server decides again at the start. */
export function ExamStart({ exam }: { exam: PublicExam }) {
  const { slug } = exam.series;
  const router = useRouter();
  const resolution = useSessionResolution();
  const student = useSessionView()?.role === "STUDENT" && resolution === "AUTHENTICATED";
  const [known, setKnown] = React.useState<{ mine: MyExam | null; profile: StudentProfile } | null>(null);
  const [round, setRound] = React.useState(0);
  const [refused, setRefused] = React.useState<Refusal | null>(null);
  const [asking, setAsking] = React.useState(false);
  const [starting, setStarting] = React.useState(false);
  const [failed, setFailed] = React.useState(false);
  const press = React.useRef(onePress());
  const again = useSignOut(withReturnTo(signInPath, examHref(slug)));

  // Nothing can be begun without the form token that this answer brings, so it is asked for until there is one (research R6).
  React.useEffect(() => {
    const left = new AbortController();
    void askWhoIsSignedIn({ again: true, signal: left.signal });
    return () => left.abort();
  }, []);
  React.useEffect(() => {
    if (!student) return;
    const left = new AbortController();
    const mine = askUntilAnswered(() => attemptsApi.mineAt(slug), left.signal).catch((error: unknown) => {
      // The exam was closed since the page was read.
      if (error instanceof ProblemError && error.problem.status === 404) return null;
      throw error;
    });
    Promise.all([mine, askUntilAnswered(readProfile, left.signal)]).then(
      ([exam, profile]) => {
        if (!left.signal.aborted) setKnown({ mine: exam, profile });
      },
      (error: unknown) => {
        if (!left.signal.aborted && error instanceof ProblemError && error.problem.status === 401) clearSession();
      },
    );
    return () => left.abort();
  }, [student, slug, round]);

  const start = () =>
    void press.current(async () => {
      setStarting(true);
      setFailed(false);
      try {
        const { id } = await attemptsApi.start(slug);
        router.push(attemptHref(id));
        return;
      } catch (error) {
        const { code, status } = error instanceof ProblemError ? error.problem : { code: "", status: 0 };
        if (status === 401) return clearSession();
        if (code === "NAME_INCOMPLETE") setKnown((now) => now && { ...now, profile: { ...now.profile, name_complete: false } });
        else if (isRefusal(code)) {
          setRefused(code);
          setRound((now) => now + 1);
        } else {
          // Pressed again it leads into the attempt that this press may have begun.
          setFailed(true);
          return;
        }
        setAsking(false);
      } finally {
        setStarting(false);
      }
    });

  if (!known) {
    return (
      <p role="status" className="mt-4 flex min-h-[50px] items-center justify-center text-sm text-muted-foreground">
        {words.start.looking}
      </p>
    );
  }
  const { mine, profile } = known;
  const wide = "mt-4 w-full";
  const link = (href: string, label: string) => (
    <Button asChild size="lg" className={wide}>
      <Link href={href}>{label}</Link>
    </Button>
  );
  const says = (sentence: string) => (
    <p role="status" className="mt-4 text-center text-base font-medium leading-[1.7] text-heading">
      {sentence}
    </p>
  );

  let way: React.ReactNode;
  if (mine?.running) way = link(attemptHref(mine.running), words.start.goOn);
  else if (refused === "SIGN_IN_AGAIN") {
    way = (
      <>
        {says(words.refused.SIGN_IN_AGAIN)}
        <Button type="button" size="lg" className={wide} disabled={again.signingOut} onClick={() => void again.signOut()}>
          {words.start.signIn}
        </Button>
      </>
    );
  } else if (mine?.state === "waiting") {
    const waiting = mine.attempts.find(({ state }) => state === "waiting");
    way = (
      <>
        {says(words.refused.AWAITING_GRADING)}
        {waiting ? link(attemptHref(waiting.id), words.start.waiting) : null}
      </>
    );
  } else if (mine?.state === "passed" || mine?.state === "no_attempts") {
    way = (
      <>
        {says(words.refused[mine.state === "passed" ? "ALREADY_PASSED" : "NO_ATTEMPTS_LEFT"])}
        {mine.best ? link(attemptHref(mine.best.id), words.start.result) : null}
      </>
    );
  } else if (!exam.open) way = says(strings.exams.waits);
  else if (mine === null || mine.state === "closed" || refused === "EXAM_CLOSED") way = says(words.refused.EXAM_CLOSED);
  else if (!profile.name_complete) {
    way = (
      <div className="mt-4 rounded-lg border border-border bg-card p-3.5">
        <p className="text-sm font-medium leading-[1.7] text-heading">{words.start.name}</p>
        <NameForm initial={profile.name} onSaved={(next) => setKnown({ mine, profile: next })} onLocked={() => setRound((now) => now + 1)} />
      </div>
    );
  } else {
    const left = standingLine(mine);
    way = (
      <>
        {left ? <p className="mt-4 text-center text-sm font-medium text-heading">{left}</p> : null}
        <Button
          type="button"
          size="lg"
          className={wide}
          onClick={() => {
            setFailed(false);
            setAsking(true);
          }}
        >
          {words.start.now}
        </Button>
        <ConfirmDialog
          open={asking}
          onOpenChange={setAsking}
          title={words.start.title}
          body={words.start.ready(exam.duration_min, exam.max_attempts)}
          confirmLabel={words.start.yes}
          cancelLabel={words.start.no}
          tone="default"
          busy={starting}
          error={failed ? strings.content.errors.connection : null}
          onConfirm={start}
          testID="start-window"
        />
      </>
    );
  }
  return (
    <section aria-label={words.title} data-testid="exam-start">
      {way}
    </section>
  );
}
