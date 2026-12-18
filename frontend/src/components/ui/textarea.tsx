import * as React from "react";
import { cn } from "@/lib/utils";
import { controlClasses } from "./control";

/** A multi-line field (Ask artboard «سؤالك»): 12px × 14px padding, 1.7 line height, not resizable. */
export const Textarea = React.forwardRef<
  HTMLTextAreaElement,
  React.TextareaHTMLAttributes<HTMLTextAreaElement>
>(({ className, rows = 5, ...props }, ref) => (
  <textarea
    ref={ref}
    rows={rows}
    className={cn(controlClasses("auto"), "resize-none leading-[1.7]", className)}
    {...props}
  />
));
Textarea.displayName = "Textarea";
