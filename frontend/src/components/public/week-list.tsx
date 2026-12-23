import Link from "next/link";
import type { WeekEntry } from "@/lib/api/public-types";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * دروس هذا الأسبوع, from the schedule (Main and HomeDesktop artboards). A lesson that is cancelled this
 * week is greyed and says so, as on the schedule (spec 003, US7).
 */
export function WeekList({ entries, mosqueName }: { entries: WeekEntry[]; mosqueName: string | null }) {
  return (
    <ul className="mt-2.5 flex flex-col gap-2 lg:mt-3.5 lg:gap-2.5">
      {entries.map((entry, index) => {
        const under = entry.notice ?? mosqueName;
        return (
          <li key={index}>
            <Link
              href="/schedule"
              className={cn(
                "flex items-stretch overflow-hidden rounded-lg border border-border bg-card focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                entry.cancelled && "text-muted-foreground",
              )}
            >
              <span
                className={cn(
                  "my-3 flex w-[76px] min-w-min shrink-0 flex-col items-center justify-center border-e border-border px-1 text-center lg:my-0 lg:w-[86px] lg:border-e-0 lg:py-2.5",
                  entry.cancelled ? "lg:bg-muted" : "lg:bg-sh-navy-900",
                )}
              >
                <span className={cn("text-xs text-muted-foreground lg:text-[15px] lg:font-semibold", !entry.cancelled && "lg:text-white")}>{strings.public.weekdays[entry.weekday - 1]}</span>
                <span className={cn("text-sm font-semibold lg:text-xs lg:font-normal", !entry.cancelled && "text-heading lg:text-sh-gold-300")}>{entry.time_text}</span>
              </span>
              <span className="flex min-w-0 flex-col justify-center p-3 lg:px-3.5">
                <span className={cn("text-[15px] font-semibold", entry.cancelled && "line-through")}>{entry.title}</span>
                {under ? <span className="text-caption text-muted-foreground">{under}</span> : null}
              </span>
            </Link>
          </li>
        );
      })}
    </ul>
  );
}
