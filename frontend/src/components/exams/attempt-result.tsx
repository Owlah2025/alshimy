import Link from "next/link";
import { Clock } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { GradedAttempt, ReviewedQuestion, WaitingAttempt } from "@/lib/api/attempts";
import { examHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.attempt;
const rightNames = words.paper.right;

type Result<T> = { attempt: T; dropped: boolean; heading: React.Ref<HTMLHeadingElement> };

/** Who submitted it, when it was not the student. */
function ByTheServer({ attempt, dropped }: { attempt: WaitingAttempt | GradedAttempt; dropped: boolean }) {
  if (!dropped && attempt.submitted_by === "student") return null;
  return <p className="mt-2 text-sm font-medium leading-[1.7] text-badge-ongoing-foreground">{dropped ? words.submittedBy.dropped : words.submittedBy.server}</p>;
}

/** Handed in, with essays to grade (Exam artboard), or taken back for another look (D17). */
export function WaitingResult({ attempt, dropped, heading }: Result<WaitingAttempt>) {
  const { auto, essays_of, reopened } = attempt;
  const row = "flex justify-between gap-3 px-3.5 py-3 text-sm";
  return (
    <div data-testid="attempt-waiting">
      <div className="px-1 pb-2 pt-4 text-center">
        <span className="mx-auto flex size-16 items-center justify-center rounded-full bg-badge-category text-badge-category-foreground">
          <Clock className="size-[30px]" strokeWidth={1.75} aria-hidden />
        </span>
        <h2 ref={heading} tabIndex={-1} className="mt-4 font-display text-[28px] font-bold leading-[1.4] text-heading focus:outline-none">
          {reopened ? words.waiting.reopenedTitle : words.waiting.title}
        </h2>
        <p className="mt-2 text-[15px] leading-[1.8] text-sh-ink-600 dark:text-muted-foreground">{reopened ? words.waiting.reopened : words.waiting.body}</p>
        <ByTheServer attempt={attempt} dropped={dropped} />
      </div>
      <dl className="mt-4 rounded-lg border border-border bg-card">
        {auto.of > 0 ? (
          <div className={cn(row, "border-b border-table-line")}>
            <dt>{words.waiting.auto}</dt>
            <dd className="font-semibold">{words.graded.of(auto.points, auto.of)}</dd>
          </div>
        ) : null}
        <div className={row}>
          <dt>{words.waiting.essays}</dt>
          <dd className="font-semibold text-badge-ongoing-foreground">{words.waiting.pending(essays_of)}</dd>
        </div>
      </dl>
      {attempt.number < attempt.attempts ? (
        <p className="mt-4 text-center text-[13px] leading-[1.7] text-muted-foreground">{words.refused.AWAITING_GRADING}</p>
      ) : null}
      <ToAccount />
    </div>
  );
}

function ToAccount() {
  return (
    <div className="p-4 text-center">
      <Button asChild className="h-12 px-[22px] text-[15px]">
        <Link href="/me">{words.toAccount}</Link>
      </Button>
    </div>
  );
}

/** The result (Exam artboard). The parts of the ijazah come with 008 (D16). */
export function GradedResult({ attempt, dropped, heading }: Result<GradedAttempt>) {
  const { passed, standing, auto, essays, review } = attempt;
  const isBest = standing.best?.id === attempt.id;
  const again = standing.state === "open" && attempt.series.slug !== null ? examHref(attempt.series.slug) : null;
  const note = [
    words.graded.number(attempt.number, attempt.attempts),
    passed && isBest ? words.graded.best : null,
    !passed && standing.attempts_left > 0 ? words.graded.left(standing.attempts_left) : null,
  ];
  const parts = [auto.of > 0 ? words.graded.auto(auto.points, auto.of) : null, essays ? words.graded.essays(essays.points, essays.of) : null];
  return (
    <div data-testid="attempt-graded">
      <div className="pb-5 pt-1 text-center">
        <div
          className={cn(
            "mx-auto flex size-[132px] flex-col items-center justify-center rounded-full border-[10px]",
            passed ? "border-sh-success dark:border-badge-completed-foreground" : "border-destructive",
          )}
        >
          <span className="text-[34px] font-bold leading-[1.3] text-heading">{attempt.percent}%</span>
          <span className="text-[13px] text-muted-foreground">{words.graded.of(attempt.points, attempt.total)}</span>
        </div>
        <h2
          ref={heading}
          tabIndex={-1}
          className={cn("mt-3 font-display text-[26px] font-bold leading-[1.4] focus:outline-none", passed ? "text-badge-completed-foreground" : "text-destructive")}
        >
          {passed ? words.graded.verdict.passed : words.graded.verdict.failed}
        </h2>
        <p className="mt-1 text-sm text-muted-foreground">{note.filter(Boolean).join(" · ")}</p>
        <p className="mt-1.5 text-[13px] text-sh-ink-600 dark:text-muted-foreground">{parts.filter(Boolean).join(" · ")}</p>
        <ByTheServer attempt={attempt} dropped={dropped} />
      </div>
      <div className="flex flex-col gap-3">
        {again ? (
          <Button asChild className="h-12 w-full text-[15px]">
            <Link href={again}>{words.graded.again}</Link>
          </Button>
        ) : null}
        {attempt.review_after ? (
          <p className="text-center text-[13px] leading-[1.7] text-muted-foreground">{words.graded.after[attempt.review_after]}</p>
        ) : null}
        {review ? <Review questions={review} /> : attempt.essay_marks.length > 0 ? <Marks marks={attempt.essay_marks} /> : null}
      </div>
      <ToAccount />
    </div>
  );
}

const list = "rounded-lg border border-border bg-card";
const listTitle = "border-b border-table-line px-3.5 py-3 font-body text-sm font-semibold text-heading";
const listRow = "flex gap-2.5 border-b border-table-line px-3.5 py-2.5 text-sm last:border-b-0";

/** The points of an essay and what the grader wrote. */
function EssayMark({ points, of }: { points: number; of: number }) {
  return (
    <span className="shrink-0 font-bold text-badge-ongoing-foreground">
      <bdi dir="ltr" aria-hidden>
        {points}/{of}
      </bdi>
      <span className="sr-only">{words.graded.of(points, of)}</span>
    </span>
  );
}

/** While the questions are closed the essays have a number and no text: another attempt may ask them again. */
function Marks({ marks }: { marks: GradedAttempt["essay_marks"] }) {
  return (
    <section aria-label={words.graded.marks} className={list} data-testid="essay-marks">
      <h3 className={listTitle}>{words.graded.marks}</h3>
      <ul>
        {marks.map(({ points, of, comment }, i) => (
          <li key={i} className={listRow}>
            <EssayMark points={points} of={of} />
            <div className="min-w-0">
              <p>{words.graded.essay(i + 1)}</p>
              {comment ? <Remark>{words.graded.comment(comment)}</Remark> : null}
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}

function Remark({ children }: { children: React.ReactNode }) {
  return <p className="whitespace-pre-line break-words text-sh-ink-600 dark:text-muted-foreground">{children}</p>;
}

function Review({ questions }: { questions: ReviewedQuestion[] }) {
  return (
    <section aria-label={words.graded.review} className={list} data-testid="attempt-review">
      <h3 className={listTitle}>{words.graded.review}</h3>
      <ol>
        {questions.map((question, i) => (
          <li key={i} className={listRow}>
            <ReviewedMark question={question} />
            <div className="flex min-w-0 flex-1 flex-col gap-0.5">
              <p className="whitespace-pre-line break-words font-medium">{question.text}</p>
              <Remark>{question.mine === null ? words.graded.empty : words.graded.mine(textOf(question, question.mine))}</Remark>
              {question.kind === "essay" ? null : (
                <p className="break-words text-badge-completed-foreground">{words.graded.right(textOf(question, question.right))}</p>
              )}
              {question.explanation ? <Remark>{question.explanation}</Remark> : null}
              {question.comment ? <Remark>{words.graded.comment(question.comment)}</Remark> : null}
            </div>
          </li>
        ))}
      </ol>
    </section>
  );
}

function ReviewedMark({ question }: { question: ReviewedQuestion }) {
  if (question.kind === "essay") return <EssayMark points={question.points} of={question.of} />;
  const right = question.points > 0;
  return (
    <span className={cn("min-w-3.5 shrink-0 font-bold", right ? "text-badge-completed-foreground" : "text-destructive")}>
      <span aria-hidden>{right ? "✓" : "✗"}</span>
      <span className="sr-only">{right ? words.graded.rightAnswer : words.graded.wrongAnswer}</span>
    </span>
  );
}

/** An answer in words: the text of an option, «صح» or «خطأ», or what was written. */
function textOf(question: ReviewedQuestion, answer: string): string {
  if (question.kind === "choice") return question.options.find(({ id }) => id === answer)?.text ?? "";
  return question.kind === "true_false" ? rightNames[answer] : answer;
}
