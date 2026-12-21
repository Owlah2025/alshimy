import Link from "next/link";
import { Hourglass } from "lucide-react";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The placeholder for a page whose feature a later spec builds. Not drawn in the prototype: it
 * follows the empty-state pattern of `DESIGN_SYSTEM.md` §7 with the page's own title, and its
 * wording is a design decision listed in `specs/001-foundation-shell/review-notes.md`.
 *
 * `public` sits in the public layout and links home; `admin` sits beside the admin sidebar and links
 * to the dashboard.
 */
export function ComingSoon({
  title,
  variant = "public",
  level: Heading = "h1",
}: {
  title: string;
  variant?: "public" | "admin";
  /** `h2` for a block inside a page that has its own title. */
  level?: "h1" | "h2";
}) {
  const admin = variant === "admin";
  return (
    <section
      aria-labelledby="coming-soon-title"
      className={cn(
        "flex flex-col items-center rounded-lg border border-dashed border-border bg-card px-6 py-14 text-center",
        admin ? "w-full" : "mx-auto w-full max-w-xl",
      )}
      data-testid="coming-soon"
    >
      <span className="mb-4 flex size-12 items-center justify-center rounded-md bg-sh-navy-50 text-sh-navy-700 dark:bg-secondary dark:text-primary [&_svg]:size-6">
        <Hourglass strokeWidth={1.75} aria-hidden />
      </span>
      <span className="rounded-sm bg-badge-ongoing px-2 py-0.5 text-xs font-semibold text-badge-ongoing-foreground">
        {strings.comingSoon.badge}
      </span>
      <Heading id="coming-soon-title" className="mt-3 text-h1 text-heading">
        {title}
      </Heading>
      <p className="mt-2 max-w-md text-small text-muted-foreground">
        {admin ? strings.comingSoon.adminBody : strings.comingSoon.body}
      </p>
      <Link
        href={admin ? "/admin" : "/"}
        className="mt-6 inline-flex h-11 items-center rounded-md border border-button-outline px-[18px] text-[15px] font-semibold text-button-outline-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
      >
        {admin ? strings.comingSoon.adminHome : strings.comingSoon.home}
      </Link>
    </section>
  );
}
