import Link from "next/link";
import type { QuestionRow } from "@/lib/api/admin-questions";
import { since } from "@/lib/formatters/since";
import { notesOf, wayOf } from "@/lib/questions/inbox";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.inbox;

const states = { received: words.tabs.new, in_progress: words.tabs.drafts, answered: words.tabs.answered, closed: words.tabs.closed };

/** One question of the list (Admin artboard, «أسئلة جديدة تانية»; D12). */
export function QuestionLine({
  question,
  now,
  withState,
  choose,
}: {
  question: QuestionRow;
  /** Null until the browser knows the time. */
  now: Date | null;
  /** Says in which part of the inbox it is, where the parts are mixed. */
  withState: boolean;
  /** Shows a box in the place of the link. */
  choose?: { on: boolean; onChange: (on: boolean) => void } | null;
}) {
  const { answering, failed } = notesOf(question);
  const facts = [
    withState ? states[question.status] : null,
    question.category?.name,
    now === null ? null : since(new Date(question.received_at), now),
    wayOf(question),
    question.close_reason === null ? null : words.closing.reasons[question.close_reason],
  ].filter((fact) => fact != null);
  const content = (
    <span className="flex min-w-0 flex-1 flex-col">
      <span className="line-clamp-2 break-words text-[15px] font-medium leading-[1.7] text-foreground" dir="auto">
        {question.excerpt}
      </span>
      <span className="text-xs leading-[1.8] text-muted-foreground">
        {facts.join(" · ")}
        {answering === null ? null : <span className="font-semibold text-primary"> · {answering}</span>}
        {failed ? <span className="font-semibold text-destructive"> · {words.failed}</span> : null}
      </span>
    </span>
  );
  const box = "flex min-h-11 items-start gap-3 px-3.5 py-3 hover:bg-accent";
  return (
    <li data-testid="question-line" className="border-b border-table-line last:border-b-0">
      {choose ? (
        <label className={cn(box, "cursor-pointer")}>
          <input
            type="checkbox"
            checked={choose.on}
            onChange={(event) => choose.onChange(event.target.checked)}
            aria-label={words.chooseOne(question.excerpt)}
            className="mt-1 size-5 shrink-0 accent-primary"
          />
          {content}
        </label>
      ) : (
        <Link
          href={`/admin/questions/${question.id}`}
          className={cn(box, "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring")}
        >
          {content}
        </Link>
      )}
    </li>
  );
}
