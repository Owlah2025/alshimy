import Link from "next/link";
import { ChevronRight } from "lucide-react";

/** The bar over an attempt (Exam artboard): back, the exam, and the time while it runs. It stays in sight on every screen. */
export function AttemptHeader({ back, backLabel, title, children }: { back: string; backLabel: string; title: string; children?: React.ReactNode }) {
  return (
    <header className="sticky top-0 z-40 shrink-0 border-b border-border bg-background" data-testid="attempt-header">
      <div className="mx-auto flex min-h-14 w-full items-center justify-between gap-2 px-2 lg:max-w-[768px] lg:px-4">
        <div className="flex min-w-0 items-center gap-1">
          <Link
            href={back}
            aria-label={backLabel}
            className="flex size-11 shrink-0 items-center justify-center rounded-md text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <ChevronRight className="size-[22px]" strokeWidth={1.75} aria-hidden />
          </Link>
          <h1 className="truncate font-body text-[15px] font-semibold leading-[1.6] text-heading">{title}</h1>
        </div>
        {children}
      </div>
    </header>
  );
}
