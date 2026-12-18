"use client";

import { useLocale } from "@/lib/i18n/locale-provider";

/**
 * `suppressHydrationWarning`: the root layout renders this on the not-found page too, which Next
 * prerenders once with no request path and therefore in the default language. On an `/en/…` address
 * the browser then renders it in English, and React reported the label and text as a hydration
 * mismatch. The browser's value is the right one; the warning is suppressed on these two elements
 * only (it does not reach their descendants).
 */
export function SkipLink() {
  const { t } = useLocale();
  return (
    <nav aria-label={t.meta.skipToContent} suppressHydrationWarning>
      <a
        suppressHydrationWarning
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:start-4 focus:top-4 focus:z-[100] focus:rounded-md focus:bg-background focus:px-4 focus:py-2 focus:font-display focus:font-bold focus:text-foreground focus:shadow-lg focus:ring-2 focus:ring-ring"
      >
        {t.meta.skipToContent}
      </a>
    </nav>
  );
}
