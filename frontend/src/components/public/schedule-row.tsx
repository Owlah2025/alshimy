import Link from "next/link";
import type { WeekEntry } from "@/lib/api/public-types";
import { seriesHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/** One lesson of the week: its day and time, and its title with the علم and the note (Schedule artboard). */
export function ScheduleRow({ entry }: { entry: WeekEntry }) {
  const { weekday, time_text, title, note, series, cancelled } = entry;
  const facts = cancelled ? strings.public.schedule.cancelled : [series?.category.name, note].filter(Boolean).join(" · ");
  const text = (
    <>
      <span className="text-[15px] font-semibold">{title}</span>
      {facts ? <span className="text-caption text-muted-foreground">{facts}</span> : null}
    </>
  );
  const box = "flex min-w-0 flex-1 flex-col justify-center gap-0.5 px-3.5 py-3";
  return (
    <li className="flex overflow-hidden rounded-lg border border-border bg-card">
      <span
        className={cn(
          "flex w-[84px] min-w-min shrink-0 flex-col items-center justify-center border-border px-1 py-3 text-center dark:border-e",
          cancelled ? "bg-muted text-muted-foreground" : "bg-sh-navy-900 text-white",
        )}
      >
        <span className="text-[15px] font-semibold">{strings.public.weekdays[weekday - 1]}</span>
        <span className={cn("text-xs", !cancelled && "text-sh-gold-300")}>{time_text}</span>
      </span>
      {series ? (
        <Link
          href={seriesHref(series.slug)}
          prefetch={false}
          className={cn(box, "hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring")}
        >
          {text}
        </Link>
      ) : (
        <span className={box}>{text}</span>
      )}
    </li>
  );
}
