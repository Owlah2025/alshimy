import * as React from "react";
import { cn } from "@/lib/utils";

/**
 * The 8-point star of the header and the admin sidebar (Main and AdminSidebar artboards): two
 * overlapping 12×12 squares, one turned 45°, drawn as a 1.5px gold outline. 22px in the mobile
 * header, 24px in the admin sidebar, 26px in the desktop header.
 *
 * Decorative: the name beside it is the accessible text, so the mark is hidden from screen readers.
 * The gold is `sh.gold-500` through `currentColor`; pass a text colour class to change it.
 */
export function StarMark({ size = 22, className }: { size?: 22 | 24 | 26; className?: string }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.5}
      aria-hidden="true"
      focusable="false"
      className={cn("shrink-0 text-sh-gold-500", className)}
    >
      <rect x="6" y="6" width="12" height="12" />
      <rect x="6" y="6" width="12" height="12" transform="rotate(45 12 12)" />
    </svg>
  );
}
