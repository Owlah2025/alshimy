import type { MarkedQuestion } from "@/lib/api/admin-attempts";
import type { ExamQuestion } from "@/lib/api/admin-exams";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.grading.counted;

type Counted = Exclude<ExamQuestion, { kind: "essay" }>;

/** What the server counted (D23): each question with the student's answer, closed while there are essays to look at. */
export function CountedAnswers({ questions, auto, open }: { questions: MarkedQuestion[]; auto: { points: number; of: number } | null; open: boolean }) {
  const counted = questions.flatMap(({ question, mine }) => (question.kind === "essay" ? [] : [{ question, mine }]));
  if (counted.length === 0 || auto === null) return null;
  return (
    <details open={open} data-testid="counted" className="rounded-lg border border-border bg-card">
      <summary className="flex min-h-11 cursor-pointer items-center px-[18px] py-3 text-small font-semibold text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring">
        {words.title(auto.points, auto.of)}
      </summary>
      <ol className="border-t border-table-line">
        {counted.map(({ question, mine }) => {
          const right = mine !== null && mine === question.right;
          return (
            <li key={question.id} className="flex gap-2.5 border-b border-table-line px-[18px] py-2.5 text-small last:border-b-0">
              <span className={cn("min-w-3.5 shrink-0 font-bold", right ? "text-badge-completed-foreground" : "text-destructive")}>
                <span aria-hidden>{right ? "✓" : "✗"}</span>
                <span className="sr-only">{right ? strings.attempt.graded.rightAnswer : strings.attempt.graded.wrongAnswer}</span>
              </span>
              <div className="flex min-w-0 flex-1 flex-col gap-0.5">
                <p className="whitespace-pre-line break-words font-medium">{question.text}</p>
                <p className="break-words text-nav-muted">{mine === null ? words.empty : words.mine(textOf(question, mine))}</p>
                {right || question.right === null ? null : (
                  <p className="break-words text-badge-completed-foreground">{words.right(textOf(question, question.right))}</p>
                )}
              </div>
            </li>
          );
        })}
      </ol>
    </details>
  );
}

/** An answer in words: the text of an option, «صح» or «خطأ». */
function textOf(question: Counted, answer: string): string {
  if (question.kind === "choice") return question.options.find(({ id }) => id === answer)?.text ?? "";
  return strings.attempt.paper.right[answer] ?? "";
}
