import Link from "next/link";
import { ChevronRight } from "lucide-react";

const bar = "sticky top-0 z-40 flex min-h-14 shrink-0 items-center gap-1 border-b border-border bg-background px-2";

function BackLink({ href, label }: { href: string; label: string }) {
  return (
    <Link
      href={href}
      aria-label={label}
      className="flex size-11 shrink-0 items-center justify-center rounded-md text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring lg:hidden"
    >
      <ChevronRight className="size-[22px]" strokeWidth={1.75} aria-hidden />
    </Link>
  );
}

/**
 * The header of a page below another one that has its own title in it (Track artboard). From 1024px it is that title
 * alone, over a page as wide as a form.
 */
export function BackTitleHeader({ href, label, title }: { href: string; label: string; title: string }) {
  return (
    <header className={`${bar} lg:static lg:z-auto lg:mx-auto lg:w-full lg:max-w-[768px] lg:border-0 lg:px-6 lg:pt-12`} data-testid="page-header">
      <BackLink href={href} label={label} />
      <h1 className="text-h2 text-heading lg:text-display">{title}</h1>
    </header>
  );
}

/**
 * The header of a lesson below 1024px (Lesson artboard): back, the series' name and «الدرس 3 من 42».
 * Back is a link to the parent page and not the browser's history, so it also works for a visitor who
 * came from WhatsApp. The page's `<h1>` is the lesson's title, further down.
 */
export function BackHeader({ href, label, name, place }: { href: string; label: string; name?: string; place?: string }) {
  return (
    <header className={`${bar} lg:hidden`} data-testid="back-header">
      <BackLink href={href} label={label} />
      <div className="flex min-w-0 flex-col">
        {name ? <span className="truncate text-caption text-muted-foreground">{name}</span> : null}
        {place ? <span className="truncate text-[15px] font-semibold leading-[1.6] text-heading">{place}</span> : null}
      </div>
    </header>
  );
}
