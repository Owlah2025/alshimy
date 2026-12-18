import Link from "next/link";
import { Compass } from "lucide-react";
import { Button } from "@/components/ui/button";
import { strings } from "@/lib/strings";

/** The page for an address that does not exist. */
export default function NotFound() {
  return (
    <main id="main" className="flex min-h-dvh items-center justify-center bg-background px-4 py-16">
      <div
        className="flex w-full max-w-xl flex-col items-center rounded-lg border border-dashed border-border bg-card px-6 py-14 text-center"
        data-testid="not-found"
      >
        <div className="mb-4 flex size-12 items-center justify-center rounded-md bg-sh-navy-50 text-sh-navy-700 dark:bg-secondary dark:text-primary [&_svg]:size-6">
          <Compass strokeWidth={1.75} aria-hidden="true" />
        </div>
        <h1 className="font-display text-[32px] font-bold leading-[1.35] text-foreground">
          {strings.notFound.title}
        </h1>
        <p className="mt-2 max-w-md text-sm leading-[1.7] text-muted-foreground">{strings.notFound.body}</p>
        <div className="mt-6">
          <Button asChild>
            <Link href="/">{strings.notFound.home}</Link>
          </Button>
        </div>
      </div>
    </main>
  );
}
