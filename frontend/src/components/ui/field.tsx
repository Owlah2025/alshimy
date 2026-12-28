import * as React from "react";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * A labelled form control (Ask artboard): the label in IBM Plex Sans Arabic 14/600, 6px above the
 * control; a required field marks its label with a destructive «*», an optional one with
 * «(اختياري)» in the muted colour; the hint or the error sits under the control.
 *
 * The «*» is decoration: the control itself carries `required`/`aria-required`, which is what a
 * screen reader announces.
 */
export function Field({
  label,
  htmlFor,
  hint,
  goodNews = false,
  unfinished = false,
  error,
  required = false,
  optional = false,
  compact = false,
  announceError = false,
  children,
  className,
}: {
  label: string;
  htmlFor: string;
  hint?: string;
  /** Prints the hint in the colour of success (AdminSettings artboard, «متوصلة»). */
  goodNews?: boolean;
  /** Prints the hint in gold: right so far, and something is missing (Auth artboard, «(2 من 3)»). */
  unfinished?: boolean;
  error?: string;
  /** Marks the label with «*». */
  required?: boolean;
  /** Marks the label with «(اختياري)». */
  optional?: boolean;
  /** The admin panels' smaller label: 13px, ink-600 (AdminContent artboard). */
  compact?: boolean;
  /** Has a screen reader read the error out as it appears, for a form that leaves the focus on its button. */
  announceError?: boolean;
  children: React.ReactNode;
  className?: string;
}) {
  const hintID = `${htmlFor}-hint`;
  const errorID = `${htmlFor}-error`;
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <label
        htmlFor={htmlFor}
        className={cn("font-body font-semibold", compact ? "text-[13px] text-nav-muted" : "text-sm text-foreground")}
      >
        {label}
        {required ? (
          <span aria-hidden className="text-destructive">
            {" "}
            *
          </span>
        ) : null}
        {optional ? (
          <span className="font-normal text-muted-foreground"> {strings.form.optional}</span>
        ) : null}
      </label>
      {children}
      {error ? (
        <p id={errorID} role={announceError ? "alert" : undefined} className="text-sm font-medium text-destructive">
          {error}
        </p>
      ) : hint ? (
        <p id={hintID} className={cn(
            "text-[13px] leading-[1.6]",
            goodNews ? "text-badge-completed-foreground" : unfinished ? "text-badge-ongoing-foreground" : "text-muted-foreground",
          )}>
          {hint}
        </p>
      ) : null}
    </div>
  );
}
