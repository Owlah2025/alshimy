import { Badge } from "@/components/ui/badge";
import type { PublicQuestion } from "@/lib/api/public-types";
import { answeredOn, kindOf } from "@/lib/questions/published";

/** The علم of a published question, what its answer has and its day (QA artboard). */
export function QuestionFacts({ question, today }: { question: PublicQuestion; today: string }) {
  return (
    <p className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
      {question.category ? <Badge size="sm">{question.category.name}</Badge> : null}
      <span>
        {kindOf(question.parts)} · {answeredOn(question, today)}
      </span>
    </p>
  );
}

/** The longer text of a question, when its title does not say all. */
export function QuestionBody({ body }: { body: string }) {
  return body ? <p className="whitespace-pre-line break-words text-[15px] leading-[1.85]">{body}</p> : null;
}
