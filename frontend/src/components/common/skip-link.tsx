import { strings } from "@/lib/strings";

/** The first focusable element on every page: jumps past the header to `#main`. */
export function SkipLink() {
  return (
    <a
      href="#main"
      className="sr-only focus:not-sr-only focus:fixed focus:start-4 focus:top-4 focus:z-[100] focus:rounded-md focus:bg-background focus:px-4 focus:py-2 focus:font-semibold focus:text-foreground focus:shadow-md focus:ring-2 focus:ring-ring"
    >
      {strings.meta.skipToContent}
    </a>
  );
}
