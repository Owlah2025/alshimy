import { Badge } from "@/components/ui/badge";
import type { ExamQuestion } from "@/lib/api/admin-exams";
import { MOST_QUESTIONS } from "@/lib/exams/question-form";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.examBuilder;

/** The questions of the AdminExam artboard: number, text, kind and points. A press opens one below. */
export function QuestionList({
  questions,
  freshID,
  selected,
  onSelect,
  onAdd,
}: {
  questions: ExamQuestion[];
  /** The one that is not saved yet. */
  freshID: string | null;
  selected: string | null;
  onSelect: (id: string) => void;
  onAdd: () => void;
}) {
  const full = questions.length >= MOST_QUESTIONS;
  return (
    <div className="rounded-lg border border-border bg-card p-2">
      <div className="flex items-center justify-between gap-3 px-2.5 py-2">
        <h2 className="font-body text-base font-semibold text-heading">{words.questions(questions.length)}</h2>
        <button
          type="button"
          id="exam-add-question"
          aria-disabled={full}
          onClick={() => (full ? undefined : onAdd())}
          className="inline-flex h-11 items-center rounded-md border border-dashed border-input bg-card px-3 text-[13px] font-semibold text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring aria-disabled:cursor-not-allowed aria-disabled:opacity-50"
        >
          {words.add}
        </button>
      </div>
      {full ? <p className="px-2.5 pb-2 text-[13px] text-muted-foreground">{words.full}</p> : null}
      {questions.length === 0 ? <p className="px-2.5 pb-3 pt-1 text-small text-muted-foreground">{words.noQuestions}</p> : null}
      <ol data-testid="exam-questions">
        {questions.map((question, i) => {
          const on = question.id === selected;
          const essay = question.kind === "essay";
          return (
            <li key={question.id}>
              <button
                type="button"
                aria-pressed={on}
                onClick={() => onSelect(question.id)}
                className={cn(
                  "flex min-h-11 w-full items-center gap-3 rounded-md px-2.5 py-3 text-start focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                  on ? "bg-badge-ongoing" : "hover:bg-accent",
                )}
              >
                <span
                  className={cn(
                    "flex size-7 shrink-0 items-center justify-center rounded-full text-[13px] font-semibold",
                    on ? "bg-primary text-primary-foreground" : "bg-badge-category text-badge-category-foreground",
                  )}
                >
                  {i + 1}
                </span>
                <span className={cn("line-clamp-2 min-w-0 flex-1 break-words text-small", on && "font-semibold", !question.text && "text-muted-foreground")}>
                  {question.text || words.untitled}
                </span>
                {question.id === freshID ? (
                  <Badge size="sm" variant="quiet">
                    {words.fresh}
                  </Badge>
                ) : (
                  <span className={cn("shrink-0 text-xs", essay ? "text-badge-ongoing-foreground" : on ? "text-nav-muted" : "text-muted-foreground")}>
                    {words.shortKinds[question.kind]} · {countOf(essay ? question.points : 1, "point")}
                  </span>
                )}
              </button>
            </li>
          );
        })}
      </ol>
    </div>
  );
}
