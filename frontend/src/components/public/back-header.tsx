import Link from "next/link";
import { ChevronRight } from "lucide-react";

/**
 * The header of a lesson below 1024px (Lesson artboard): back, the series' name and «الدرس 3 من 42».
 * Back is a link to the parent page and not the browser's history, so it also works for a visitor who
 * came from WhatsApp. The page's `<h1>` is the lesson's title, further down.
 */
export function BackHeader({ href, label, name, place }: { href: string; label: string; name: string; place?: string }) {
  return (
    <header
      className="sticky top-0 z-40 flex min-h-14 shrink-0 items-center gap-1 border-b border-border bg-background px-2 lg:hidden"
      data-testid="back-header"
    >
      <Link
        href={href}
        aria-label={label}
        className="flex size-11 shrink-0 items-center justify-center rounded-md text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <ChevronRight className="size-[22px]" strokeWidth={1.75} aria-hidden />
      </Link>
      <div className="flex min-w-0 flex-col">
        <span className="truncate text-caption text-muted-foreground">{name}</span>
        {place ? <span className="text-[15px] font-semibold leading-[1.6] text-heading">{place}</span> : null}
      </div>
    </header>
  );
}
