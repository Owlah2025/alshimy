import * as React from "react";
import { cn } from "@/lib/utils";

/** The white side panel of the AdminContent artboard. Its heading can take focus when it changes. */
export const Panel = React.forwardRef<
  HTMLHeadingElement,
  { title: string; children: React.ReactNode; className?: string; testID?: string }
>(({ title, children, className, testID }, heading) => (
  <section
    aria-label={title}
    data-testid={testID}
    className={cn("flex min-w-0 flex-col gap-3.5 rounded-lg border border-border bg-card p-[18px]", className)}
  >
    <h2 ref={heading} tabIndex={-1} className="font-body text-lg font-semibold text-heading focus:outline-none">
      {title}
    </h2>
    {children}
  </section>
));
Panel.displayName = "Panel";

/** Ties a control to the hint or error `Field` prints under it. */
export function describe(id: string, error?: string, hint?: string) {
  return {
    id,
    "aria-invalid": error ? true : undefined,
    "aria-describedby": error ? `${id}-error` : hint ? `${id}-hint` : undefined,
  } as const;
}

/** The square icon buttons of a list's rows, with a 44px target. */
export const iconButtonClass =
  "inline-flex size-11 shrink-0 items-center justify-center rounded-md text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 [&_svg]:size-[18px]";

/** The text buttons inside the panels («استبدال» in the artboard), with a 44px target. */
export const textButtonClass =
  "inline-flex min-h-11 shrink-0 items-center rounded-sm px-1.5 text-[13px] font-semibold text-primary hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-50";
