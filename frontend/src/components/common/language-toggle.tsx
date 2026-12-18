"use client";

import * as React from "react";
import { usePathname, useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { useLocale } from "@/lib/i18n/locale-provider";
import { localeSwitchLabel } from "@/lib/i18n/config";
import { switchLocalePath } from "@/lib/i18n/locale-path";
import { confirmLeave } from "@/lib/navigation/leave-guard";

/**
 * The one language switch for the whole product.
 *
 * On a locale-addressed route (`/[locale]/…`) the URL is part of the application's state, so
 * switching language performs real navigation to the equivalent path. Mutating `lang`/`dir` while
 * the URL still says `/ar/…` leaves the document disagreeing with its own address: a reload, a
 * shared link, or a Back press all return the visitor to the previous language.
 *
 * Routes that carry no locale segment — the landing page, the auth screens, `/staff` — have no
 * locale-addressed equivalent (there is no `/[locale]/page.tsx`), so the saved preference is
 * switched in place rather than navigating somewhere that would 404.
 */
export function LanguageToggle() {
  const { locale, t } = useLocale();
  const switchLanguage = useSwitchLanguage();

  return (
    <Button
      variant="outline"
      size="icon"
      onClick={switchLanguage}
      aria-label={t.meta.switchToAria}
      className="font-display text-[13px] font-bold"
    >
      <span dir="ltr">{localeSwitchLabel[locale]}</span>
    </Button>
  );
}

/** The switch itself, for a control that is not this button (the unified sidebar's row). */
export function useSwitchLanguage(): () => void {
  const { locale, setLocale, toggleLocale } = useLocale();
  const router = useRouter();
  const pathname = usePathname();

  return function switchLanguage() {
    const next = locale === "ar" ? "en" : "ar";
    // Read the query at click time rather than through `useSearchParams`, which would force every
    // page carrying the header into dynamic rendering for a value only this handler needs.
    const search = typeof window === "undefined" ? "" : window.location.search;
    const target = switchLocalePath(pathname, search, next);

    if (target === null) {
      toggleLocale();
      return;
    }

    // A new language is a new address: work that lives under this one (a running upload) would stop.
    if (!confirmLeave(target)) return;
    setLocale(next);
    router.push(target);
  };
}
