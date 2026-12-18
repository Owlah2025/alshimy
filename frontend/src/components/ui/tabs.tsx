"use client";

import * as React from "react";
import * as TabsPrimitive from "@radix-ui/react-tabs";
import { cn } from "@/lib/utils";

/**
 * The site's tab set (Series artboard: السلاسل العلمية · محاضرات متفرقة).
 *
 * Radix owns the roving focus, the `aria-selected`/`aria-controls` wiring and the arrow-key
 * behaviour, which are the parts a hand-built tab strip gets wrong.
 *
 * Radix resolves direction from its own context and never reads `document.dir`, so a tab set given
 * no direction moves its arrow keys left-to-right while it is painted right-to-left. The site is
 * Arabic only, so `Tabs` defaults to `dir="rtl"`.
 *
 * Tabs share the strip equally, 44px high, IBM Plex Sans Arabic 15/600. The selected tab is marked
 * by a 3px gold underline as well as by its darker text, so the state survives a monochrome
 * rendering. The segmented style of the same primitive is `segmented.tsx`.
 */
const Tabs = React.forwardRef<
  React.ElementRef<typeof TabsPrimitive.Root>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Root>
>(({ dir = "rtl", ...props }, ref) => <TabsPrimitive.Root ref={ref} dir={dir} {...props} />);
Tabs.displayName = TabsPrimitive.Root.displayName;

const TabsList = React.forwardRef<
  React.ElementRef<typeof TabsPrimitive.List>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.List>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.List
    ref={ref}
    className={cn("grid auto-cols-fr grid-flow-col border-b border-border", className)}
    {...props}
  />
));
TabsList.displayName = TabsPrimitive.List.displayName;

const TabsTrigger = React.forwardRef<
  React.ElementRef<typeof TabsPrimitive.Trigger>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Trigger>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Trigger
    ref={ref}
    className={cn(
      "-mb-px inline-flex h-11 items-center justify-center whitespace-nowrap border-b-[3px] border-transparent px-3 font-body text-[15px] font-semibold text-muted-foreground transition-colors duration-fast",
      "hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
      "data-[state=active]:border-sh-gold-500 data-[state=active]:text-sh-navy-900 dark:data-[state=active]:text-foreground",
      "disabled:pointer-events-none disabled:opacity-60",
      className,
    )}
    {...props}
  />
));
TabsTrigger.displayName = TabsPrimitive.Trigger.displayName;

const TabsContent = React.forwardRef<
  React.ElementRef<typeof TabsPrimitive.Content>,
  React.ComponentPropsWithoutRef<typeof TabsPrimitive.Content>
>(({ className, ...props }, ref) => (
  <TabsPrimitive.Content
    ref={ref}
    className={cn("focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring", className)}
    {...props}
  />
));
TabsContent.displayName = TabsPrimitive.Content.displayName;

export { Tabs, TabsList, TabsTrigger, TabsContent };
