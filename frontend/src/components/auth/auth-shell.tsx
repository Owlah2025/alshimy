"use client";

import * as React from "react";
import Link from "next/link";
import { LockKeyhole } from "lucide-react";
import { ThemeToggle } from "@/components/common/theme-toggle";
import { useSite } from "@/components/site-provider";
import { strings } from "@/lib/strings";
import { AuthShellNavigation } from "./auth-shell-navigation";

/**
 * Who this screen is talking to.
 *
 * The side panel describes the journey the visitor is on. A student signing up or in follows the
 * three admission steps; someone already signed in, changing a required password, is told they are
 * one step from going back to work instead of being told they are creating an account. So the
 * audience picks the panel, and the screen says which of its steps it actually is.
 *
 * The full redesign of these screens to the Auth and Reset artboards is spec 007; until then they
 * keep their inherited structure and take the alshimy tokens.
 */
export type AuthAudience = "student" | "session";

export function AuthShell({
  title,
  intro,
  audience = "student",
  /**
   * Zero-based index of the step this screen is. Omitted where the journey has
   * no steps, or where the screen is a side path — recovery is not step three
   * of registering, so it lights nothing rather than lighting the wrong thing.
   */
  activeStep,
  children,
}: {
  title: string;
  intro: string;
  audience?: AuthAudience;
  activeStep?: number;
  children: React.ReactNode;
}) {
  const site = useSite();
  const panel = strings.auth.shell[audience];
  return (
    <main id="main" className="min-h-dvh bg-background lg:grid lg:grid-cols-[minmax(0,1.05fr)_minmax(360px,0.72fr)]">
      <section className="flex min-h-dvh flex-col px-5 py-5 sm:px-8 lg:px-12 lg:py-8 xl:px-20">
        <header className="flex items-center justify-between gap-4">
          <Link
            href="/"
            aria-label={strings.meta.logoHomeAria}
            className="font-display text-xl font-bold text-foreground"
          >
            {site.sheikhShortName}
          </Link>
          <div className="ms-auto flex items-center gap-2">
            <ThemeToggle />
          </div>
        </header>

        <div className="mx-auto flex w-full max-w-[560px] flex-1 flex-col justify-center py-12 sm:py-16">
          <p className="mb-3 text-sm font-semibold text-sh-gold-700 dark:text-sh-gold-300">
            {panel.eyebrow}
          </p>
          <h1 className="max-w-xl font-display text-[32px] font-bold leading-[1.35]">{title}</h1>
          <p className="mt-4 max-w-lg text-base leading-[1.8] text-muted-foreground">{intro}</p>
          <div className="mt-8">{children}</div>
        </div>

        <footer className="flex flex-col items-start justify-between gap-3 border-t pt-5 text-sm text-muted-foreground sm:flex-row sm:items-center sm:gap-4">
          {/* Reads the requested destination, so it needs a Suspense boundary
              to keep these screens statically renderable. */}
          <React.Suspense fallback={null}>
            <AuthShellNavigation />
          </React.Suspense>
          <span className="flex items-center gap-2">
            <LockKeyhole className="size-4" strokeWidth={1.75} aria-hidden />
            {strings.auth.shell.privacy}
          </span>
        </footer>
      </section>

      <aside className="relative hidden bg-sh-navy-900 text-white lg:sticky lg:top-0 lg:flex lg:h-dvh lg:flex-col lg:justify-between lg:self-start lg:overflow-y-auto lg:p-12 xl:p-16">
        <div className="relative">
          <span className="inline-flex rounded-pill border border-sh-gold-300/40 px-4 py-2 text-xs text-sh-gold-300">
            {site.mosqueLine}
          </span>
          <h2 className="mt-8 max-w-md font-display text-4xl font-bold leading-[1.45] text-white">
            {panel.sideTitle}
          </h2>
          <p className="mt-5 max-w-md text-lg leading-8 text-white/70">{panel.sideBody}</p>
        </div>

        {panel.steps.length > 0 ? (
          <ol className="relative mt-12 space-y-0">
            {panel.steps.map((step, index) => {
              const current = index === activeStep;
              return (
                <li key={step} className="relative flex min-h-20 items-start gap-5">
                  {index < panel.steps.length - 1 ? (
                    <span className="absolute start-[15px] top-8 h-12 w-px bg-white/25" aria-hidden />
                  ) : null}
                  <span
                    className={`relative z-10 grid size-8 shrink-0 place-items-center rounded-full border text-xs font-semibold ${
                      current
                        ? "border-sh-gold-500 bg-sh-gold-500 text-sh-navy-900"
                        : "border-white/35 bg-sh-navy-900 text-white/70"
                    }`}
                  >
                    {index + 1}
                  </span>
                  <span className="pt-1 text-lg font-semibold">
                    {step}
                    {/* The lit marker is a colour difference on a decorative
                        list. Said in text as well, so it is not colour-only. */}
                    {current ? <span className="sr-only"> — {strings.auth.common.currentStep}</span> : null}
                  </span>
                </li>
              );
            })}
          </ol>
        ) : null}
      </aside>
    </main>
  );
}
