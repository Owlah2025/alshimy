import Link from "next/link";
import { PlayIcon } from "@/components/player/icons";
import { shortLength } from "@/lib/formatters/count";
import { cn } from "@/lib/utils";

/** The bordered card that holds recording rows (Main and Series artboards). */
export function RecordingList({ className, children }: { className?: string; children: React.ReactNode }) {
  return <ul className={cn("overflow-hidden rounded-lg border border-border bg-card", className)}>{children}</ul>;
}

/** A recording in a list: the play sign, the title over its facts, and its length at the end. */
export function RecordingRow({
  href,
  title,
  facts,
  media,
  seconds,
  className,
}: {
  href: string;
  title: string;
  facts: React.ReactNode;
  /** «فيديو وصوت», in a column of its own from 1024px (HomeDesktop artboard). */
  media?: string | null;
  seconds: number | null;
  className?: string;
}) {
  return (
    <li className="border-b border-table-line last:border-b-0">
      <Link
        href={href}
        prefetch={false}
        className={cn(
          "flex items-center gap-3 p-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring lg:gap-3.5 lg:px-[18px] lg:py-3.5",
          className,
        )}
      >
        <span className="flex size-10 shrink-0 items-center justify-center rounded-full bg-badge-category text-badge-category-foreground lg:size-11">
          <PlayIcon size={16} />
        </span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="text-[15px] font-semibold leading-[1.6] lg:text-base">{title}</span>
          <span className="text-caption text-muted-foreground lg:text-sm">{facts}</span>
        </span>
        {media ? <span className="hidden text-sm text-muted-foreground lg:inline">{media}</span> : null}
        {seconds === null ? null : (
          <span className="shrink-0 text-end text-caption text-muted-foreground lg:w-[52px] lg:text-sm">{shortLength(seconds)}</span>
        )}
      </Link>
    </li>
  );
}
