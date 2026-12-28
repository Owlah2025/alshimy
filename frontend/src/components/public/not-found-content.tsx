import Link from "next/link";
import { Compass } from "lucide-react";
import { SitePage } from "@/components/public/page-main";
import { Button } from "@/components/ui/button";
import { strings } from "@/lib/strings";

/**
 * The one "not found" page (D4, D16): for an address that no page has, and for a record that is missing
 * or not public. It says the same in both cases, so it tells nobody that a hidden record exists.
 */
export function NotFoundContent() {
  return (
    <SitePage>
      <NotFoundCard />
    </SitePage>
  );
}

/** The same words without the site around them. */
export function NotFoundCard() {
  return (
    <div
      className="mx-auto flex w-full max-w-xl flex-col items-center rounded-lg border border-dashed border-border bg-card px-6 py-14 text-center"
      data-testid="not-found"
    >
      <div className="mb-4 flex size-12 items-center justify-center rounded-md bg-sh-navy-50 text-sh-navy-700 dark:bg-secondary dark:text-primary [&_svg]:size-6">
        <Compass strokeWidth={1.75} aria-hidden="true" />
      </div>
      <h1 className="text-h1 text-foreground">{strings.notFound.title}</h1>
      <p className="mt-2 max-w-md text-small text-muted-foreground">{strings.notFound.body}</p>
      <div className="mt-6">
        <Button asChild>
          <Link href="/">{strings.notFound.home}</Link>
        </Button>
      </div>
    </div>
  );
}
