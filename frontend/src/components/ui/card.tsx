import * as React from "react";
import { Slot } from "@radix-ui/react-slot";
import { cn } from "@/lib/utils";

/**
 * A card (Series artboard): the card surface, a 1px `--border` hairline, 12px corners and no shadow
 * (§4: cards use a border, not elevation). `overflow-hidden` so a pattern cover or a list of rows
 * keeps the corners.
 *
 * `asChild` exists because a card is a surface, not an element: a series card is a link, and
 * wrapping the link in a div that carries the card's border adds a node that says nothing to anyone
 * reading the page by its structure.
 */
const Card = React.forwardRef<
  HTMLDivElement,
  React.HTMLAttributes<HTMLDivElement> & { interactive?: boolean; asChild?: boolean }
>(({ className, interactive = false, asChild = false, ...props }, ref) => {
  const Comp = asChild ? Slot : "div";
  return (
  <Comp
    ref={ref}
    className={cn(
      "overflow-hidden rounded-lg border border-border bg-card text-card-foreground",
      interactive &&
        "transition-colors duration-fast ease-out-soft hover:border-input focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
      className,
    )}
    {...props}
  />
  );
});
Card.displayName = "Card";

const CardHeader = React.forwardRef<
  HTMLDivElement,
  React.HTMLAttributes<HTMLDivElement>
>(({ className, ...props }, ref) => (
  <div ref={ref} className={cn("flex flex-col gap-1 p-4", className)} {...props} />
));
CardHeader.displayName = "CardHeader";

/** A card's title: the Title role of §3 (IBM Plex Sans Arabic 16/600), not Amiri. */
const CardTitle = React.forwardRef<
  HTMLDivElement,
  React.HTMLAttributes<HTMLHeadingElement>
>(({ className, ...props }, ref) => (
  <h3
    ref={ref}
    className={cn("font-body text-base font-semibold leading-[1.6]", className)}
    {...props}
  />
));
CardTitle.displayName = "CardTitle";

const CardContent = React.forwardRef<
  HTMLDivElement,
  React.HTMLAttributes<HTMLDivElement>
>(({ className, ...props }, ref) => (
  <div ref={ref} className={cn("p-4 pt-0", className)} {...props} />
));
CardContent.displayName = "CardContent";

const CardFooter = React.forwardRef<
  HTMLDivElement,
  React.HTMLAttributes<HTMLDivElement>
>(({ className, ...props }, ref) => (
  <div
    ref={ref}
    className={cn("flex items-center p-4 pt-0", className)}
    {...props}
  />
));
CardFooter.displayName = "CardFooter";

export { Card, CardHeader, CardTitle, CardContent, CardFooter };
