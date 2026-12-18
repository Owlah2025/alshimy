import type * as React from "react";
import type { LucideIcon } from "lucide-react";
import { cn } from "@/lib/utils";

/**
 * The V3 prototype's status pill (D-119 item 13): 0.74rem bold, an optional 12px icon, and one of
 * its fixed tones. Text colours are the AA-safe "strong" tokens on their soft grounds, so a pill
 * reads the same in either theme.
 */
export type V3BadgeTone =
  | "live"
  | "draft"
  | "changes"
  | "soon"
  | "locked"
  | "danger"
  | "archived"
  | "owned"
  | "accent"
  | "info";

const TONE: Record<V3BadgeTone, string> = {
  live: "bg-gx-success-soft text-gx-success-strong",
  owned: "bg-gx-success-soft text-gx-success-strong",
  draft: "border-gx-ink-200 bg-gx-ink-100 text-gx-ink-700",
  changes: "bg-gx-blue-50 text-primary dark:bg-primary/15",
  info: "bg-gx-blue-50 text-primary dark:bg-primary/15",
  soon: "bg-[#efe9ff] text-[#5b34c4]",
  locked: "bg-[#fff4e0] text-[#8a4b00]",
  danger: "bg-[#fdecea] text-gx-orange-700",
  archived: "border-dashed border-gx-ink-300 bg-gx-ink-100 text-gx-ink-600",
  accent: "bg-gx-orange-50 text-gx-orange-700",
};

export function V3Badge({
  tone,
  icon: Icon,
  children,
  className,
  ...rest
}: {
  tone: V3BadgeTone;
  icon?: LucideIcon;
  children: React.ReactNode;
  className?: string;
} & Omit<React.HTMLAttributes<HTMLSpanElement>, "children">) {
  return (
    <span
      {...rest}
      className={cn(
        "inline-flex items-center gap-[5px] whitespace-nowrap rounded-full border border-transparent px-[9px] py-px text-[0.74rem] font-bold leading-[1.6]",
        TONE[tone],
        className,
      )}
    >
      {Icon ? <Icon className="size-3 shrink-0" aria-hidden /> : null}
      {children}
    </span>
  );
}
