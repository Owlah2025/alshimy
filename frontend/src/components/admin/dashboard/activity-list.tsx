import Link from "next/link";
import { activityLine, type Tone } from "@/lib/admin/board";
import type { Activity } from "@/lib/api/dashboard";
import { since } from "@/lib/formatters/since";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { headingClass } from "./heading";

const words = strings.board;

const dots: Record<Tone, string> = {
  question: "bg-sh-navy-700 dark:bg-primary",
  good: "bg-switch-on",
  bad: "bg-destructive",
  other: "bg-sh-gold-500 dark:bg-muted-foreground",
};

const rowClass = "flex min-h-11 gap-3 px-4 py-3 text-small";

/** «آخر النشاط»: what happened, without a name of an asker or a word of a question, because the board stays open on screens. */
export function ActivityList({ activities, now }: { activities: Activity[]; now: Date }) {
  return (
    <section aria-labelledby="board-activity" className="rounded-lg border border-border bg-card">
      <h2 id="board-activity" className={cn(headingClass, "border-b border-table-line px-4 py-3.5")}>
        {words.activity}
      </h2>
      {activities.length === 0 ? <p className="px-4 py-3 text-small text-muted-foreground">{words.noActivity}</p> : null}
      <ul data-testid="board-activity" className="divide-y divide-table-line">
        {activities.map((activity, index) => {
          const line = activityLine(activity);
          if (line === null) return null;
          const row = (
            <>
              <span aria-hidden className={cn("mt-2 size-2 shrink-0 rounded-full", dots[line.tone])} />
              <span className="min-w-0 flex-1 break-words">{line.text}</span>
              <time dateTime={activity.at} className="shrink-0 text-xs leading-[2] text-muted-foreground">
                {since(new Date(activity.at), now)}
              </time>
            </>
          );
          return (
            <li key={`${activity.at} ${activity.kind} ${index}`}>
              {activity.link === null ? (
                <div className={rowClass}>{row}</div>
              ) : (
                <Link
                  href={activity.link}
                  className={cn(rowClass, "hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring")}
                >
                  {row}
                </Link>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
