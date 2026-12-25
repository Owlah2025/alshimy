import * as React from "react";
import Link from "next/link";
import { Check, ChevronRight, type LucideIcon } from "lucide-react";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * The frame of the pages of an account (Auth and Reset artboards): the navy band with the way back, the heading and one
 * sentence, and the rest below. On a computer the same card stands in the middle (D6).
 */
export function AuthPage({
  heading,
  intro,
  back,
  children,
}: {
  heading: string;
  intro: string;
  back?: { href: string; label: string };
  children: React.ReactNode;
}) {
  return (
    <main id="main" className="min-h-dvh bg-background sm:flex sm:items-center sm:justify-center sm:px-6 sm:py-10">
      <div className="w-full sm:max-w-[440px] sm:overflow-hidden sm:rounded-lg sm:border sm:border-border">
        <header className="bg-pattern px-2 pb-[22px] pt-2 text-sh-ivory">
          {back ? (
            <Link
              href={back.href}
              aria-label={back.label}
              data-testid="auth-back"
              className="flex size-11 items-center justify-center rounded-md text-sh-ivory focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-sh-gold-300"
            >
              <ChevronRight className="size-[22px]" strokeWidth={1.75} aria-hidden />
            </Link>
          ) : (
            <div className="h-11" />
          )}
          <div className="px-3">
            <h1 className="font-display text-[28px] font-bold leading-[1.6] text-white">{heading}</h1>
            <p className="mt-1 text-sm leading-[1.7] text-on-navy-muted">{intro}</p>
          </div>
        </header>
        <div className="p-4 sm:p-6">
          <noscript>
            <p className="mb-4 rounded-lg border border-border bg-card p-4 text-sm">{strings.auth.page.noScript}</p>
          </noscript>
          {children}
        </div>
      </div>
    </main>
  );
}

/** «حساب جديد» and «تسجيل الدخول», drawn as tabs. They are links, so each has its own address. */
export function AuthTabs({ here, signup, login }: { here: "signup" | "login"; signup: string; login: string }) {
  const { label, ...names } = strings.auth.page.tabs;
  const hrefs = { signup, login };
  return (
    <nav aria-label={label} className="grid grid-cols-2 rounded-[10px] bg-secondary p-1">
      {(["signup", "login"] as const).map((id) => (
        <Link
          key={id}
          href={hrefs[id]}
          aria-current={id === here ? "page" : undefined}
          className={cn(
            "flex h-10 items-center justify-center rounded-md text-[15px] font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
            id === here ? "bg-card text-heading" : "text-nav-muted",
          )}
        >
          {names[id]}
        </Link>
      ))}
    </nav>
  );
}

/** A step that is over, in the middle: its mark, one line in Amiri and one sentence. It takes the focus when it appears. */
export function AuthDone({ title, body, icon: Icon = Check, children }: { title: string; body: string; icon?: LucideIcon; children: React.ReactNode }) {
  const box = React.useRef<HTMLDivElement>(null);
  React.useEffect(() => box.current?.focus(), []);
  return (
    <div className="pt-4" data-testid="auth-done">
      <div ref={box} tabIndex={-1} className="text-center focus:outline-none">
        <span className="mx-auto flex size-16 items-center justify-center rounded-full bg-badge-completed text-badge-completed-foreground">
          <Icon className="size-[30px]" strokeWidth={2} aria-hidden />
        </span>
        <p className="mt-3.5 font-display text-[26px] font-bold leading-[1.6] text-heading">{title}</p>
        <p className="mt-1 text-sm leading-[1.7] text-nav-muted">{body}</p>
      </div>
      <div className="mt-5 flex flex-col gap-2.5">{children}</div>
    </div>
  );
}
