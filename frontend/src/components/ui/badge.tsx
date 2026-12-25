import * as React from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "@/lib/utils";

/**
 * Status, live and علم badges (Tokens artboard «الشارات», `DESIGN_SYSTEM.md` §7): 13px IBM Plex
 * Sans Arabic 600, 3px × 10px, 6px corners; `sm` is the 12px badge the screens use on cards and rows.
 *
 * - `ongoing` (متجدد · جارية) and `pending` (قيد المراجعة): gold tint, gold-700 text.
 * - `completed` (مكتملة): success tint, success text.
 * - `live` (مباشر الآن): a red pill with a white dot.
 * - `award` (عليها إجازة): a gold outline.
 * - `category` (an علم such as فقه): navy tint, navy text.
 *
 * Every pair is a component token in `globals.css`, set for both themes.
 */
const badgeVariants = cva(
  "inline-flex items-center gap-1.5 whitespace-nowrap rounded-sm font-body font-semibold",
  {
    variants: {
      variant: {
        ongoing: "bg-badge-ongoing text-badge-ongoing-foreground",
        pending: "bg-badge-ongoing text-badge-ongoing-foreground",
        completed: "bg-badge-completed text-badge-completed-foreground",
        live: "rounded-pill bg-sh-live text-white",
        award: "border border-badge-award text-badge-award-foreground",
        category: "bg-badge-category text-badge-category-foreground",
        // The video column of the AdminContent artboard: يوتيوب and صوت فقط.
        youtube: "bg-badge-youtube text-badge-youtube-foreground",
        quiet: "bg-secondary text-nav-muted",
        // «فشل» of the same column.
        failed: "bg-badge-youtube text-destructive",
      },
      size: {
        default: "px-2.5 py-[3px] text-[13px] leading-[1.5]",
        sm: "px-2.5 py-[3px] text-xs leading-[1.5]",
      },
    },
    defaultVariants: { variant: "category", size: "default" },
  },
);

export interface BadgeProps
  extends React.HTMLAttributes<HTMLSpanElement>,
    VariantProps<typeof badgeVariants> {}

function Badge({ className, variant, size, children, ...props }: BadgeProps) {
  return (
    <span className={cn(badgeVariants({ variant, size }), className)} {...props}>
      {variant === "live" ? <span aria-hidden className="size-2 shrink-0 rounded-full bg-white" /> : null}
      {children}
    </span>
  );
}

export { Badge, badgeVariants };
