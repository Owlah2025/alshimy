import * as React from "react";
import { cn } from "@/lib/utils";

/** The drawing of a chip, for the button here and for the links of `filter-chips.tsx`. */
export function chipClass(pressed: boolean, className?: string): string {
  return cn(
    "relative inline-flex h-9 shrink-0 items-center whitespace-nowrap rounded-pill border px-[14px] font-body text-sm font-medium transition-colors duration-fast ease-out-soft",
    "after:absolute after:-inset-y-1 after:start-0 after:end-0 after:content-['']",
    "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
    "disabled:cursor-not-allowed disabled:opacity-50",
    pressed
      ? "border-primary bg-primary text-primary-foreground"
      : "border-border bg-card text-foreground hover:border-input",
    className,
  );
}

/**
 * A filter chip (Series artboard: the علم chips كل العلوم · عقيدة · فقه …): a 36px pill with 14px
 * inline padding, IBM Plex Sans Arabic 14/500. Off, it is the card surface with a hairline border;
 * pressed, it takes the primary colour (navy with white text, gold with navy text in dark).
 *
 * A toggle button with `aria-pressed`. The visible pill is 36px high; an invisible 4px margin above
 * and below makes the target 44px.
 */
export const Chip = React.forwardRef<
  HTMLButtonElement,
  React.ButtonHTMLAttributes<HTMLButtonElement> & { pressed?: boolean }
>(({ pressed = false, className, type = "button", ...props }, ref) => (
  <button
    ref={ref}
    type={type}
    aria-pressed={pressed}
    className={chipClass(pressed, className)}
    {...props}
  />
));
Chip.displayName = "Chip";
