"use client";

import * as React from "react";
import { Eye, EyeOff } from "lucide-react";
import { Input } from "./input";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * A password field that can be read back.
 *
 * Several of the screens asking for a password ask twice. Typing a passphrase
 * blind, twice, on a phone keyboard is where "both passwords must match" comes
 * from — the reveal is not a convenience here, it is what keeps a password the
 * reader cannot see from becoming a password they cannot enter.
 *
 * The control is a real `<button>` inside the field, so it is reachable by
 * keyboard and named to a screen reader. `aria-pressed` carries the state:
 * an icon swap alone says nothing to anyone not looking at it.
 *
 * `dir="ltr"` stays on the input regardless of page direction — a password is
 * an opaque sequence, not prose, and revealing it in an Arabic page must not
 * reorder it. The button sits at the logical `end` of the wrapper, which
 * inherits the page direction (always RTL), so the control lands on the
 * reader's trailing edge: the left.
 *
 * Those two facts pull in opposite directions, and that is the whole reason
 * this file has to say anything about padding at all. `padding-inline-end` on
 * the input resolves against the *input's* direction, which is pinned to LTR,
 * so it reserves space on the right, under nothing, while the button sits over
 * the text on the left. The reserved space is the input's inline *start*
 * (`ps-12`), which in an LTR field is the left, where the button is.
 */
export const PasswordInput = React.forwardRef<
  HTMLInputElement,
  Omit<React.InputHTMLAttributes<HTMLInputElement>, "type">
>(({ className, ...props }, ref) => {
  const [revealed, setRevealed] = React.useState(false);
  const Icon = revealed ? EyeOff : Eye;
  const label = revealed
    ? strings.auth.common.hidePassword
    : strings.auth.common.showPassword;

  return (
    <div className="relative">
      <Input
        ref={ref}
        type={revealed ? "text" : "password"}
        dir="ltr"
        className={cn("ps-12", className)}
        {...props}
      />
      <button
        type="button"
        onClick={() => setRevealed((previous) => !previous)}
        aria-pressed={revealed}
        aria-label={label}
        title={label}
        className="absolute inset-y-0 end-0 grid w-12 place-items-center rounded-e-md text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
      >
        <Icon className="size-5" strokeWidth={1.75} aria-hidden />
      </button>
    </div>
  );
});
PasswordInput.displayName = "PasswordInput";
