import * as React from "react";
import { cn } from "@/lib/utils";

/**
 * Tag — a quiet metadata label (a media type, a count), optionally with a leading icon. Distinct
 * from `Badge`, which marks a status, a live broadcast or an علم. Same shape as a badge (6px
 * corners, 12px type), in the muted colours, so it never competes with one.
 */
const Tag = React.forwardRef<HTMLSpanElement, React.HTMLAttributes<HTMLSpanElement>>(
  ({ className, children, ...props }, ref) => (
    <span
      ref={ref}
      className={cn(
        "inline-flex items-center gap-1.5 whitespace-nowrap rounded-sm bg-muted px-2.5 py-[3px] font-body text-xs font-medium leading-[1.5] text-muted-foreground [&_svg]:size-3.5",
        className,
      )}
      {...props}
    >
      {children}
    </span>
  ),
);
Tag.displayName = "Tag";

export { Tag };
