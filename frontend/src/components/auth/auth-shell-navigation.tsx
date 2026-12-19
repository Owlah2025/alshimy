"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { safeReturnTo } from "@/lib/identity/return-to";
import { strings } from "@/lib/strings";

/**
 * The way out of an admission screen.
 *
 * The visitor can always go back to the start of the site, and back to the page they came from
 * when the journey actually came from one. `safeReturnTo` revalidates the destination here rather
 * than trusting that an earlier screen checked it: every hop is an entry point, and a value that
 * could leave this origin is dropped rather than rendered as a link the visitor is invited to follow.
 */
export function AuthShellNavigation() {
  const searchParams = useSearchParams();
  const destination = safeReturnTo(searchParams.get("returnTo"));

  return (
    <nav
      aria-label={strings.nav.primaryNavigation}
      data-testid="auth-shell-navigation"
      className="flex flex-wrap items-center gap-x-4 gap-y-2"
    >
      {destination ? (
        <Link className="font-semibold hover:text-foreground" href={destination} data-testid="auth-back">
          {strings.auth.common.backToPage}
        </Link>
      ) : null}
      <Link className="font-semibold hover:text-foreground" href="/" data-testid="auth-home">
        {strings.auth.common.homeLink}
      </Link>
    </nav>
  );
}
