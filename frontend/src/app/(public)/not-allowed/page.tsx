import type { Metadata } from "next";
import Link from "next/link";
import { ShieldAlert } from "lucide-react";
import { SitePage } from "@/components/public/page-main";
import { strings } from "@/lib/strings";

export const metadata: Metadata = {
  title: strings.notAllowed.title,
  robots: { index: false, follow: false },
};

/**
 * Where a signed-in account without admin rights lands when it opens `/admin`. Not drawn in the
 * prototype: it follows the empty-state pattern inside the public layout, and is listed as a design
 * decision in `specs/001-foundation-shell/review-notes.md`.
 */
export default function NotAllowedPage() {
  return (
    <SitePage>
      <section
        aria-labelledby="not-allowed-title"
        className="mx-auto flex w-full max-w-xl flex-col items-center rounded-lg border border-border bg-card px-6 py-14 text-center"
        data-testid="not-allowed"
      >
        <span className="mb-4 flex size-12 items-center justify-center rounded-md bg-badge-ongoing text-badge-ongoing-foreground [&_svg]:size-6">
          <ShieldAlert strokeWidth={1.75} aria-hidden />
        </span>
        <h1 id="not-allowed-title" className="text-h1 text-heading">
          {strings.notAllowed.title}
        </h1>
        <p className="mt-2 max-w-md text-small text-muted-foreground">{strings.notAllowed.body}</p>
        <div className="mt-6 flex flex-wrap justify-center gap-2.5">
          <Link
            href="/"
            className="inline-flex h-11 items-center rounded-md bg-primary px-[18px] text-[15px] font-semibold text-primary-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
          >
            {strings.notAllowed.home}
          </Link>
          <Link
            href="/auth/login?returnTo=%2Fadmin"
            className="inline-flex h-11 items-center rounded-md border border-button-outline px-[18px] text-[15px] font-semibold text-button-outline-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
          >
            {strings.notAllowed.signIn}
          </Link>
        </div>
      </section>
    </SitePage>
  );
}
