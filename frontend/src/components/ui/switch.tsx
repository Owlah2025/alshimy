"use client";

import * as React from "react";
import { cn } from "@/lib/utils";

type SwitchProps = Omit<React.ButtonHTMLAttributes<HTMLButtonElement>, "onChange" | "value"> & {
  /** Controlled state. Leave unset, with `defaultChecked`, for an uncontrolled switch. */
  checked?: boolean;
  defaultChecked?: boolean;
  onCheckedChange?: (checked: boolean) => void;
};

/**
 * An on/off switch (`DESIGN_SYSTEM.md` §8; Menu, Admin, AdminSettings artboards).
 *
 * A `role="switch"` button with `aria-checked`, so Space and Enter toggle it and a screen reader
 * announces it as a switch. The track is 50×30 — `--switch-on` when on, `--switch-off` when off —
 * with a white 24px knob 3px from the edge. The page is RTL, so the knob sits on the inline start
 * (the right) when off and moves to the inline end (the left) when on.
 *
 * The visible track is 30px high; an invisible 7px margin around it makes the target 44px tall.
 * Name it with `aria-label` or `aria-labelledby`.
 */
export const Switch = React.forwardRef<HTMLButtonElement, SwitchProps>(
  ({ checked, defaultChecked = false, onCheckedChange, onClick, disabled, className, ...props }, ref) => {
    const [uncontrolled, setUncontrolled] = React.useState(defaultChecked);
    const on = checked ?? uncontrolled;

    return (
      <button
        ref={ref}
        type="button"
        role="switch"
        aria-checked={on}
        data-state={on ? "checked" : "unchecked"}
        disabled={disabled}
        onClick={(event) => {
          onClick?.(event);
          if (event.defaultPrevented) return;
          if (checked === undefined) setUncontrolled(!on);
          onCheckedChange?.(!on);
        }}
        className={cn(
          "relative inline-flex h-[30px] w-[50px] shrink-0 rounded-pill transition-colors duration-base ease-out-soft",
          "after:absolute after:-inset-[7px] after:content-['']",
          "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
          "disabled:cursor-not-allowed disabled:opacity-50",
          on ? "bg-switch-on" : "bg-switch-off",
          className,
        )}
        {...props}
      >
        <span
          aria-hidden
          className={cn(
            "absolute top-[3px] size-6 rounded-full bg-white transition-[inset-inline-start] duration-base ease-out-soft",
            on ? "start-[23px]" : "start-[3px]",
          )}
        />
      </button>
    );
  },
);
Switch.displayName = "Switch";
