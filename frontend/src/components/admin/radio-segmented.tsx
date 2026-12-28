"use client";

import * as React from "react";
import { cn } from "@/lib/utils";

export type RadioOption<T extends string> = { value: T; label: string; disabled?: boolean };

/** A few choices side by side in one track (AdminContent and AdminImport artboards): a group of radios. */
export function RadioSegmented<T extends string>({
  id,
  label,
  options,
  value,
  onChange,
  describedBy,
  hideLabel = false,
  children,
}: {
  id: string;
  label: string;
  options: RadioOption<T>[];
  value: T;
  onChange: (value: T) => void;
  describedBy?: string;
  /** Where a heading beside the track says it already; a screen reader still hears it. */
  hideLabel?: boolean;
  /** Under the track. */
  children?: React.ReactNode;
}) {
  return (
    <fieldset className="flex min-w-0 flex-col gap-1.5" aria-describedby={describedBy}>
      <legend className={hideLabel ? "sr-only" : "mb-1.5 text-[13px] font-semibold text-nav-muted"}>{label}</legend>
      <div className="grid auto-cols-fr grid-flow-col rounded-[10px] bg-secondary p-1">
        {options.map((option) => (
          <label
            key={option.value}
            className={cn(
              "relative flex h-9 items-center justify-center rounded-md text-[13px] font-semibold text-nav-muted",
              "has-[:checked]:bg-card has-[:checked]:text-heading has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring",
              option.disabled ? "cursor-not-allowed" : "cursor-pointer",
            )}
          >
            <input
              type="radio"
              name={id}
              value={option.value}
              checked={value === option.value}
              disabled={option.disabled}
              onChange={() => onChange(option.value)}
              // 36px as drawn: the clear radio over it also covers the track's padding, 44px in all.
              className="absolute -inset-y-1 inset-x-0 h-11 w-full cursor-[inherit] opacity-0"
            />
            <span className={option.disabled ? "opacity-70" : undefined}>{option.label}</span>
          </label>
        ))}
      </div>
      {children}
    </fieldset>
  );
}
