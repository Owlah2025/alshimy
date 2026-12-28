import * as React from "react";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { nameMistake, nameWords, onlyMarks } from "@/lib/identity/full-name";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.auth.signup;

/**
 * The three-word name of an account (Auth artboard; BR-A2), at sign-up and in «حسابي». What is wrong with it stands under the
 * field while somebody types; `refused` is set once it was sent like that.
 */
export const NameField = React.forwardRef<
  HTMLInputElement,
  { value: string; onChange: (value: string) => void; refused?: boolean; className?: string }
>(({ value, onChange, refused = false, className }, ref) => {
  const hint = hintFor(value);
  return (
    <Field
      label={words.name}
      htmlFor="full-name"
      required
      hint={hint.red ? undefined : hint.text}
      goodNews={hint.fits}
      unfinished={!hint.fits && value.trim() !== ""}
      error={hint.red ? hint.text : undefined}
      className={className}
    >
      <Input
        id="full-name"
        ref={ref}
        autoComplete="name"
        required
        className={cn("font-display text-[19px]", hint.fits && "border-sh-success dark:border-badge-completed-foreground")}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        aria-invalid={refused && !hint.fits ? true : undefined}
        aria-describedby={hint.red ? "full-name-error" : "full-name-hint"}
      />
    </Field>
  );
});
NameField.displayName = "NameField";

/** What stands under the name while it is typed. */
function hintFor(typed: string): { text: string; fits?: true; red?: true } {
  const hints = words.nameHint;
  if (typed.trim() === "") return { text: hints.empty };
  switch (nameMistake(typed)) {
    case null:
      return { text: hints.fits, fits: true };
    case "LETTERS_ONLY":
      return { text: onlyMarks(typed) ? hints.marks : hints.letters, red: true };
    case "TOO_FEW_WORDS":
      return { text: hints.fewWords(nameWords(typed)) };
    case "TOO_SHORT":
      return { text: hints.short };
    case "TOO_LONG":
      return { text: hints.long, red: true };
  }
}
