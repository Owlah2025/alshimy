import * as React from "react";
import Link from "next/link";
import { Clock } from "lucide-react";
import { answersSection, isOpen } from "@/components/layout/navigation";
import { Button } from "@/components/ui/button";
import { strings } from "@/lib/strings";

/**
 * Why no question can be sent now (Ask artboard, the day's limit; D4): the drawn card with a title or the
 * admins' message, and the way to the published answers. The form gives it the focus when it appears.
 */
export const AskCard = React.forwardRef<HTMLDivElement, { title?: string; text: string }>(({ title, text }, ref) => (
  <div
    ref={ref}
    tabIndex={-1}
    role="status"
    data-testid="ask-card"
    className="scroll-mt-20 rounded-lg border border-sh-gold-300 bg-card p-5 text-center focus:outline-none dark:border-border"
  >
    <span className="mx-auto flex size-[52px] items-center justify-center rounded-full bg-badge-ongoing text-badge-ongoing-foreground">
      <Clock className="size-6" strokeWidth={1.75} aria-hidden />
    </span>
    {title ? <p className="mt-3 text-[17px] font-semibold text-heading">{title}</p> : null}
    <p className="mt-1 whitespace-pre-line break-words text-sm leading-[1.7] text-nav-muted">{text}</p>
    {isOpen(answersSection) ? (
      <Button asChild variant="secondary" size="sm" className="mt-3.5">
        <Link href={answersSection.href}>{strings.public.ask.browse}</Link>
      </Button>
    ) : null}
  </div>
));
AskCard.displayName = "AskCard";
