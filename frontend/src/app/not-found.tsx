"use client";

import * as React from "react";
import Link from "next/link";
import { Compass } from "lucide-react";
import { StorefrontFrame } from "@/components/catalog/storefront-frame";
import { Button } from "@/components/ui/button";
import { useLocale } from "@/lib/i18n/locale-provider";

/**
 * The page for an address that does not exist, in the reader's language.
 *
 * Next prerenders this page once, at build time, with no request path, so its server HTML can only
 * be in the default language; the language the address names (`/ar/…`, `/en/…`) is known only in
 * the browser, where `LocaleProvider` reads it from the path. Rendering the frame before then would
 * send Arabic to an `/en/…` reader and then contradict it at hydration. So the page renders its
 * frame and copy once mounted, from the real address, and an empty landmark until then (a moment
 * on a page nobody stays on).
 *
 * It sits in the storefront frame (which owns the `main` landmark) so the reader keeps the header,
 * the language switch and a way back, instead of a blank page. The card follows `EmptyState`, but
 * its title is the page's `h1`.
 */
export default function NotFound() {
  const [mounted, setMounted] = React.useState(false);
  React.useEffect(() => setMounted(true), []);
  if (!mounted) return <main id="main" className="min-h-screen" />;
  return <NotFoundPage />;
}

function NotFoundPage() {
  const { locale, t } = useLocale();
  const copy = t.notFound;
  return (
    <StorefrontFrame>
      <div className="mx-auto w-full max-w-3xl px-4 sm:px-6" data-testid="not-found">
        <div className="flex flex-col items-center rounded-lg border border-dashed border-border bg-card px-6 py-14 text-center">
          <div className="mb-4 flex size-12 items-center justify-center rounded-md bg-gx-blue-50 text-gx-blue-600 [&_svg]:size-6">
            <Compass aria-hidden="true" />
          </div>
          <h1 className="font-display text-2xl font-bold text-foreground">{copy.title}</h1>
          <p className="mt-2 max-w-md text-sm leading-relaxed text-muted-foreground">{copy.body}</p>
          <div className="mt-6 flex flex-wrap items-center justify-center gap-3">
            <Button asChild>
              <Link href={`/${locale}/catalog`}>{copy.catalogue}</Link>
            </Button>
            <Button asChild variant="outline">
              <Link href="/">{copy.home}</Link>
            </Button>
          </div>
        </div>
      </div>
    </StorefrontFrame>
  );
}
