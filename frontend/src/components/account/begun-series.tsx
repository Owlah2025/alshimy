import Link from "next/link";
import type { BegunSeries as Series } from "@/lib/api/identity";
import { strings } from "@/lib/strings";

const words = strings.account.listening;

/** «أكمل الاستماع» (Account artboard): the series that the student began, the last one first. */
export function BegunSeries({ series }: { series: Series[] }) {
  if (series.length === 0) {
    return (
      <div className="mt-2.5 rounded-lg border border-border bg-card px-3.5 pb-1 pt-3">
        <p className="text-[15px] leading-[1.7] text-muted-foreground">{words.empty}</p>
        <Link
          href="/series"
          className="inline-flex min-h-11 items-center rounded-sm text-sm font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {words.find}
        </Link>
      </div>
    );
  }
  return (
    <ul className="mt-2.5 flex flex-col gap-2.5" data-testid="begun-series">
      {series.map(({ title, slug, heard, lessons }) => (
        <li key={slug}>
          <Link
            href={`/series/${encodeURIComponent(slug)}`}
            className="block rounded-lg border border-border bg-card px-3.5 py-3 text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <span className="flex items-baseline justify-between gap-3">
              <span className="min-w-0 break-words text-[15px] font-semibold">{title}</span>
              <span className="shrink-0 text-[13px] text-muted-foreground">{words.heard(heard, lessons)}</span>
            </span>
            <span aria-hidden className="mt-2 block h-1.5 overflow-hidden rounded-pill bg-border">
              <span className="block h-full rounded-pill bg-primary" style={{ width: `${(heard / lessons) * 100}%` }} />
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}
