"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import * as React from "react";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { adminMessage } from "@/lib/admin/messages";
import { examsApi, type Exam, type ExamGap, type ExamQuestion } from "@/lib/api/admin-exams";
import { ProblemError } from "@/lib/api/problem";
import { moved, newQuestion } from "@/lib/exams/question-form";
import { strings } from "@/lib/strings";
import { Notice, type NoticeValue } from "../notice";
import { PageHeader } from "../page-header";
import { useAction } from "../use-action";
import { ExamPreview } from "./exam-preview";
import { ExamSettings } from "./exam-settings";
import { ExamWindows, type Asking } from "./exam-windows";
import { QuestionForm } from "./question-form";
import { QuestionList } from "./question-list";
import { useExam } from "./use-exam";

const words = strings.examBuilder;
const leaveWords = { ...words.windows.leave, cancel: strings.content.cancel };
const quietAction = "border-input bg-card px-4 text-small font-medium text-primary dark:text-foreground";

/** The builder of an exam (AdminExam artboard; US5). Nothing here reaches a student before it is published (FR-019). */
export function ExamBuilder({ initial }: { initial: Exam }) {
  const router = useRouter();
  const guard = useLeaveGuard(leaveWords, { links: true });
  const { exam, act } = useExam(initial);
  /** A new question, until it is saved. */
  const [fresh, setFresh] = React.useState<ExamQuestion | null>(null);
  const [selected, setSelected] = React.useState<string | null>(initial.questions[0]?.id ?? null);
  // A new choice starts a new form. A question that was just saved keeps its form, with the result in it.
  const [formKey, setFormKey] = React.useState(0);
  const heading = React.useRef<HTMLHeadingElement>(null);
  const moveFocus = React.useRef(false);
  const [missing, setMissing] = React.useState<ExamGap[]>([]);
  const gaps = React.useRef<HTMLElement>(null);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const [asking, setAsking] = React.useState<Asking | null>(null);
  const [previewing, setPreviewing] = React.useState(false);
  const publishing = useAction();

  React.useEffect(() => {
    if (!moveFocus.current) return;
    moveFocus.current = false;
    heading.current?.focus();
  }, [formKey]);
  React.useEffect(() => {
    if (missing.length > 0) gaps.current?.focus();
  }, [missing]);

  const questions = fresh ? [...exam.questions, fresh] : exam.questions;
  const at = questions.findIndex((question) => question.id === selected);
  const open = at < 0 ? null : questions[at];

  /** Opens a question in a new form, or none; what was not saved is gone. */
  const show = (id: string | null, focus = true) => {
    moveFocus.current = focus && id !== null;
    setSelected(id);
    setFormKey((key) => key + 1);
  };
  const select = (id: string) => {
    if (id === selected) return heading.current?.focus();
    guard.leave(() => {
      setFresh(null);
      show(id);
    });
  };
  const add = () =>
    guard.leave(() => {
      const question = newQuestion(() => crypto.randomUUID());
      setFresh(question);
      show(question.id);
    });
  /** Goes on without an unsaved question, after a yes. */
  const withoutUnsaved = (action: () => void) =>
    guard.leave(() => {
      if (fresh) setFresh(null);
      show(fresh ? (exam.questions.at(-1)?.id ?? null) : selected, false);
      action();
    });

  const change = (work: (exam: Exam) => Promise<Exam>, done: (before: Exam, after: Exam) => string) =>
    void publishing.run(async () => {
      setNotice(null);
      setMissing([]);
      const before = exam;
      try {
        const after = await act(work);
        setNotice({ ok: done(before, after) });
      } catch (error) {
        const problem = error instanceof ProblemError ? error.problem : null;
        // The page did not know of an attempt that began meanwhile, so it had not asked.
        if (problem?.code === "CHOOSE_PUBLISHING") return setAsking("wording");
        if (problem?.missing) setMissing(problem.missing);
        else setNotice({ error });
      }
      setAsking(null);
    });
  const publish = (as: "correction" | "version" | null) =>
    change(
      (current) => examsApi.publish(current.id, current.version, as),
      (before, { series }) => {
        if (before.published) return words.changesPublished;
        return series.status === "completed" && series.state === "published" ? words.published : words.publishedOnly;
      },
    );
  const askToPublish = () =>
    withoutUnsaved(() => (exam.draft && exam.changed !== null && exam.attempts > 0 ? setAsking(exam.changed) : publish(null)));

  const goTo = ({ question, what }: ExamGap) => {
    if (question) return select(question);
    if (what === "questions") return add();
    document.getElementById(what === "duration" ? "exam-duration" : "exam-attempts")?.focus();
  };

  const { series } = exam;
  const canPublish = !exam.published || exam.draft;
  return (
    <>
      <PageHeader
        crumb={
          <>
            <Link href="/admin/exams" className="text-primary hover:underline">
              {words.title}
            </Link>{" "}
            ‹{" "}
            <Link href={`/admin/series/${series.id}`} className="text-primary hover:underline">
              {series.title}
            </Link>{" "}
            ‹ {words.crumb}
          </>
        }
        title={words.heading(series.title)}
        actions={
          <>
            {exam.questions.length > 0 ? (
              // Filled from what is saved, so an unsaved question is asked about first.
              <Button type="button" variant="secondary" size="sm" className={quietAction} onClick={() => withoutUnsaved(() => setPreviewing(true))}>
                {strings.attempt.preview.open}
              </Button>
            ) : null}
            {exam.draft && exam.published_questions !== null ? (
              <Button type="button" variant="secondary" size="sm" className={quietAction} onClick={() => setAsking("discard")}>
                {words.discard}
              </Button>
            ) : null}
            {exam.published ? (
              <Button type="button" variant={canPublish ? "secondary" : "primary"} size="sm" className={canPublish ? quietAction : "text-small"} onClick={() => setAsking("close")}>
                {words.close}
              </Button>
            ) : null}
            {canPublish ? (
              <Button type="button" size="sm" className="text-small" disabled={publishing.busy} onClick={askToPublish}>
                {exam.published ? words.publishChanges : words.publish}
              </Button>
            ) : null}
          </>
        }
      >
        <Badge size="sm" variant={exam.published ? "completed" : "quiet"} data-testid="exam-state">
          {strings.content.states[exam.published ? "published" : "draft"]}
        </Badge>
        {exam.published && exam.draft ? (
          <Badge size="sm" variant="pending" className="whitespace-normal">
            {words.changedBadge}
          </Badge>
        ) : null}
        {series.award_type !== "none" ? (
          <Badge size="sm" variant="award" className="whitespace-normal">
            {words.award[series.award_type]}
          </Badge>
        ) : null}
      </PageHeader>

      <div className="mt-4 flex flex-col gap-2.5 empty:hidden">
        {missing.length > 0 ? (
          <section
            ref={gaps}
            tabIndex={-1}
            aria-label={words.missing.title}
            data-testid="exam-missing"
            className="rounded-[10px] bg-badge-youtube px-4 py-3 text-small text-badge-youtube-foreground focus:outline-none"
          >
            <p className="font-semibold">{words.missing.title}</p>
            <ul>
              {missing.map((gap) => {
                const number = gap.question ? exam.questions.findIndex(({ id }) => id === gap.question) + 1 : 0;
                return (
                  <li key={`${gap.question ?? ""}${gap.what}`}>
                    <button
                      type="button"
                      onClick={() => goTo(gap)}
                      className="inline-flex min-h-11 items-center rounded-sm text-start underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      {number > 0 ? words.missing.of(number, words.missing[gap.what]) : words.missing[gap.what]}
                    </button>
                  </li>
                );
              })}
            </ul>
          </section>
        ) : null}
        <Notice value={notice} />
        {series.status === "ongoing" || series.state !== "published" ? (
          <p className="rounded-[10px] bg-badge-ongoing px-4 py-3 text-small text-badge-ongoing-foreground" data-testid="exam-waits">
            {series.status === "ongoing" ? words.seriesOngoing : words.seriesHidden}
          </p>
        ) : null}
      </div>

      <div className="mt-[22px] flex flex-wrap items-start gap-5">
        <div className="flex min-w-0 flex-[999_1_520px] flex-col gap-3.5">
          <QuestionList questions={questions} freshID={fresh?.id ?? null} selected={selected} onSelect={select} onAdd={add} />
          {open ? (
            <QuestionForm
              key={formKey}
              question={open}
              number={at + 1}
              fresh={open === fresh}
              canUp={at > 0}
              canDown={at < exam.questions.length - 1}
              onSave={async (question) => {
                const after = await act((current) => examsApi.saveQuestion(current.id, current.version, question));
                setFresh(null);
                return after.questions.find(({ id }) => id === question.id) ?? question;
              }}
              onRemove={async () => {
                if (open === fresh) setFresh(null);
                else await act((current) => examsApi.removeQuestion(current.id, current.version, open.id));
                guard.setDirty(false);
                show((exam.questions.filter(({ id }) => id !== open.id)[Math.max(0, at - 1)] ?? null)?.id ?? null);
              }}
              onMove={async (by) => {
                await act((current) => {
                  const order = moved(current.questions.map(({ id }) => id), open.id, by);
                  return order ? examsApi.order(current.id, current.version, order) : Promise.resolve(current);
                });
              }}
              onDirty={guard.setDirty}
              headingRef={heading}
            />
          ) : null}
        </div>
        <ExamSettings exam={exam} act={act} onDelete={() => setAsking("remove")} />
      </div>

      <ExamWindows
        asking={asking}
        running={exam.running}
        busy={publishing.busy}
        error={publishing.error ? adminMessage(publishing.error) : null}
        onClose={() => setAsking(null)}
        onPublish={publish}
        onHide={() => change((current) => examsApi.close(current.id, current.version), () => words.closed)}
        onDiscard={() =>
          change(
            async (current) => {
              const after = await examsApi.discardDraft(current.id, current.version);
              guard.setDirty(false);
              setFresh(null);
              show(after.questions[0]?.id ?? null, false);
              return after;
            },
            () => words.discarded,
          )
        }
        onDelete={() =>
          void publishing.run(async () => {
            await examsApi.remove(exam.id, exam.version);
            guard.setDirty(false);
            router.push("/admin/exams");
            router.refresh();
          })
        }
      />
      <ExamPreview exam={exam} open={previewing} onClose={() => setPreviewing(false)} />
      {guard.dialog}
    </>
  );
}
