import Link from "next/link";
import { Badge } from "@/components/ui/badge";
import type { AttemptRow } from "@/lib/api/admin-attempts";
import { since } from "@/lib/formatters/since";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.grading;

/** One attempt of the list (AdminGrading artboard). `now` is null until the browser knows the time. */
export function QueueRow({ row, now, on, done, onChoose }: { row: AttemptRow; now: Date | null; on: boolean; done: boolean; onChoose: () => void }) {
  const { auto, submitted_at: at } = row;
  const facts = [now && at ? since(new Date(at), now) : null, auto && auto.of > 0 ? words.auto(auto.points, auto.of) : null].filter((fact) => fact !== null);
  return (
    <li>
      <Link
        href={`/admin/grading/${row.id}`}
        aria-current={on ? "true" : undefined}
        onClick={onChoose}
        className={cn(
          "flex flex-col gap-1 rounded-md p-3 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
          on ? "lg:bg-badge-ongoing" : "hover:bg-accent",
        )}
      >
        <span className="flex items-start justify-between gap-2">
          <span className="min-w-0 break-words text-[15px] font-semibold text-foreground">{row.student.name}</span>
          <Badge size="sm" variant={done ? "completed" : "category"} className="shrink-0 px-2 py-0.5">
            {done ? words.tags.done : words.tags.waiting}
          </Badge>
        </span>
        <span className="break-words text-[13px] text-nav-muted">
          {row.series.title} · {words.number(row.number)}
        </span>
        <span className={cn("text-xs", on ? "text-nav-muted" : "text-muted-foreground")}>{facts.length > 0 ? facts.join(" · ") : <span aria-hidden>&nbsp;</span>}</span>
      </Link>
    </li>
  );
}
