"use client";

import * as React from "react";
import { cn } from "@/lib/utils";

/**
 * A horizontally scrolling box that a keyboard user can scroll (WCAG 2.1.1).
 *
 * Content wider than the box — a table on a phone — is only reachable by scrolling, and a box with
 * nothing focusable inside cannot be scrolled from the keyboard. So the box becomes a tab stop, and
 * a named region (its label, else its table's caption), but only while it actually overflows: a table that fits adds
 * no extra stop to the tab order.
 */
export function ScrollRegion({
  children,
  className,
  label,
}: {
  children: React.ReactNode;
  className?: string;
  /** The region's accessible name, announced when the box takes focus. */
  label?: string;
}) {
  const ref = React.useRef<HTMLDivElement>(null);
  const [scrollable, setScrollable] = React.useState(false);
  // Without an explicit label the region borrows its table's caption, so a focused box is never
  // announced as nothing.
  const [captionLabel, setCaptionLabel] = React.useState<string | undefined>(
    undefined,
  );

  React.useEffect(() => {
    const element = ref.current;
    if (!element) return;
    const measure = () => {
      setScrollable(element.scrollWidth > element.clientWidth + 1);
      setCaptionLabel(
        element.querySelector("caption")?.textContent?.trim() || undefined,
      );
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    // Watch every direct child, so a table swapped in after loading is measured too.
    for (const child of Array.from(element.children)) observer.observe(child);
    return () => observer.disconnect();
  }, []);

  const name = label ?? captionLabel;
  return (
    <div
      ref={ref}
      className={cn(
        "overflow-x-auto focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2",
        className,
      )}
      data-scrollable={scrollable ? "true" : undefined}
      tabIndex={scrollable ? 0 : undefined}
      role={scrollable && name ? "region" : undefined}
      aria-label={scrollable && name ? name : undefined}
    >
      {children}
    </div>
  );
}
