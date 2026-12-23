"use client";

import * as React from "react";
import { Switch } from "@/components/ui/switch";

/** A setting that is on or off, with the line that says what it does (AdminImport artboard). */
export function SwitchLine({
  label,
  hint,
  checked,
  disabled,
  onChange,
}: {
  label: string;
  hint: string;
  checked: boolean;
  disabled?: boolean;
  onChange: (on: boolean) => void;
}) {
  const id = React.useId();
  return (
    <div className="flex items-center justify-between gap-3 rounded-[10px] bg-background p-3">
      <span className="flex min-w-0 flex-col">
        <span id={`${id}-label`} className="text-small font-semibold">
          {label}
        </span>
        <span id={`${id}-hint`} className="text-xs leading-[1.6] text-muted-foreground">
          {hint}
        </span>
      </span>
      <Switch
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
        aria-labelledby={`${id}-label`}
        aria-describedby={`${id}-hint`}
      />
    </div>
  );
}
