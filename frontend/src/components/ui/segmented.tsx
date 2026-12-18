"use client";

import * as React from "react";
import * as TabsPrimitive from "@radix-ui/react-tabs";
import { cn } from "@/lib/utils";

/**
 * The segmented style of the tab set (Lesson artboard: فيديو · صوت فقط; Admin: خاص · قابل للنشر).
 * Use it inside `Tabs` from `./tabs`, which supplies the RTL direction and the keyboard behaviour.
 *
 * A `--secondary` track with 4px of padding and 10px corners (the prototype's value, between the
 * 8px and 12px steps of the scale), and equal 38px segments with 8px corners; the selected segment
 * is a card-coloured thumb with the strong text colour, the others are secondary text. IBM Plex
 * Sans Arabic 14/600.
 */
const SegmentedList = React.forwardRef<
  React.ElementRef<typeof TabsPrimitive.List>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.List
    ref={ref}
    className={cn("grid auto-cols-fr grid-flow-col rounded-[10px] bg-secondary p-1", className)}
    {...props}
  />
));
SegmentedList.displayName = "SegmentedList";

const SegmentedTrigger = React.forwardRef<
  React.ElementRef<typeof TabsPrimitive.Trigger>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Trigger
    ref={ref}
    className={cn(
      "inline-flex h-[38px] items-center justify-center whitespace-nowrap rounded-md px-3 font-body text-sm font-semibold text-sh-ink-600 transition-colors duration-fast dark:text-muted-foreground",
      "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
      "data-[state=active]:bg-card data-[state=active]:text-sh-navy-900 dark:data-[state=active]:text-foreground",
      "disabled:pointer-events-none disabled:opacity-60",
      className,
    )}
    {...props}
  />
));
SegmentedTrigger.displayName = "SegmentedTrigger";

export { SegmentedList, SegmentedTrigger };
