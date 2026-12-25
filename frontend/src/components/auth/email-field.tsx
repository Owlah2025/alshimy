"use client";

import * as React from "react";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { slipIn } from "@/lib/questions/email-slip";
import { strings } from "@/lib/strings";

/** After leaving the address: long enough that a press on something below is over before anything moves. */
const SLIP_AFTER_MS = 250;

/** The address of an account, with the question for a slip like «gmial.com» (spec 006, D3). It has no `name`, see `AskForm`. */
export const EmailField = React.forwardRef<
  HTMLInputElement,
  { id: string; value: string; onChange: (value: string) => void; error?: string; marked?: boolean }
>(({ id, value, onChange, error, marked = true }, ref) => {
  const input = React.useRef<HTMLInputElement>(null);
  React.useImperativeHandle(ref, () => input.current!);
  const [slip, setSlip] = React.useState<string | null>(null);
  const timer = React.useRef<ReturnType<typeof setTimeout>>();
  React.useEffect(() => () => clearTimeout(timer.current), []);

  const change = (typed: string) => {
    clearTimeout(timer.current);
    setSlip(null);
    onChange(typed);
  };
  const { slip: words } = strings.public.ask;
  return (
    <div>
      <Field label={strings.auth.signup.email} htmlFor={id} required={marked} error={error}>
        <Input
          id={id}
          ref={input}
          // Not type="email": the browser would rewrite a domain such as «masjİd» as xn--… before the form sees it, and a
          // code would go to an address that nobody typed.
          type="text"
          inputMode="email"
          autoComplete="email"
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          dir="ltr"
          required
          placeholder="name@example.com"
          className="text-end"
          value={value}
          onChange={(event) => change(event.target.value)}
          onBlur={() => {
            timer.current = setTimeout(() => setSlip(slipIn(value)), SLIP_AFTER_MS);
          }}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
        />
      </Field>
      <div role="status">
        {slip ? (
          <button
            type="button"
            onClick={() => {
              change(slip);
              input.current?.focus();
            }}
            className="flex min-h-11 items-center rounded-md text-sm font-medium text-primary underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            <span>
              {words.before}
              <bdi dir="ltr">{slip}</bdi>
              {words.after}
            </span>
          </button>
        ) : null}
      </div>
    </div>
  );
});
EmailField.displayName = "EmailField";
