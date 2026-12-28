import Link from "next/link";
import { ChevronLeft } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import type { AttemptRow } from "@/lib/api/admin-attempts";
import { resultOf, stateTag } from "@/lib/exams/attempt-list";
import { formatMoment } from "@/lib/formatters/date";
import { strings } from "@/lib/strings";

/** One attempt of a student, with the way to read it. */
export function AttemptLine({ attempt }: { attempt: AttemptRow }) {
  const tag = stateTag(attempt);
  const result = resultOf(attempt);
  return (
    <li className="border-b border-table-line last:border-b-0">
      <Link
        href={`/admin/grading/${attempt.id}`}
        className="flex min-h-11 items-center gap-2.5 px-3.5 py-2 text-small hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
      >
        <span className="flex min-w-0 flex-1 flex-wrap items-center gap-x-2.5 gap-y-1">
          <span className="font-medium text-foreground">{strings.grading.number(attempt.number)}</span>
          <Badge size="sm" variant={tag.tone}>
            {tag.text}
          </Badge>
          {result ? <span className="text-nav-muted">{result}</span> : null}
          <span className="text-[13px] text-muted-foreground">{formatMoment(attempt.started_at)}</span>
        </span>
        <ChevronLeft className="size-4 shrink-0 text-chevron" strokeWidth={2} aria-hidden />
      </Link>
    </li>
  );
}
