import * as React from "react";
import { cn } from "@/lib/utils";
import { controlClasses, type ControlSize } from "./control";

/**
 * A native `<select>`, wearing the design system.
 *
 * The Ask artboard's «العلم» select: the field's height and border, 10px inline padding, 15px text.
 *
 * It stays a native select. The one thing a custom listbox would buy is styling the options, and
 * the things it would cost — keyboard behaviour, mobile pickers, form semantics — are the things
 * a phone-first form depends on.
 */
export const Select = React.forwardRef<
  HTMLSelectElement,
  React.SelectHTMLAttributes<HTMLSelectElement> & { controlSize?: ControlSize }
>(({ className, controlSize = "default", children, ...props }, ref) => (
  <select ref={ref} className={cn(controlClasses(controlSize), "px-[10px] text-[15px]", className)} {...props}>
    {children}
  </select>
));
Select.displayName = "Select";
