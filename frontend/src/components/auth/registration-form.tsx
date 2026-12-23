"use client";

import * as React from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useHumanCheck, WithHumanCheck } from "@/components/auth/human-check";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { PasswordInput } from "@/components/ui/password-input";
import { Alert } from "@/components/ui/alert";
import { registerStudent } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import {
  asciiEmail,
  passwordMinimum,
  validDisplayName,
  validEmail,
  validPassword,
} from "@/lib/identity/validation";
import { humanCheckMessage } from "@/lib/identity/human-check";
import { withReturnTo } from "@/lib/identity/return-to";
import {
  challengeParameter,
  rememberChallenge,
} from "@/lib/identity/verification-challenge";
import { strings } from "@/lib/strings";

type FieldErrors = Partial<Record<"display_name" | "email" | "password", string>>;
type FieldName = keyof FieldErrors;
type FieldRefs = Record<FieldName, React.RefObject<HTMLInputElement>>;

const fieldOrder: FieldName[] = ["display_name", "email", "password"];

function focusFirstError(errors: FieldErrors, refs: FieldRefs) {
  const first = fieldOrder.find((field) => errors[field]);
  if (first) refs[first].current?.focus();
}

export function RegistrationForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [fields, setFields] = React.useState({ displayName: "", email: "", password: "" });
  const [errors, setErrors] = React.useState<FieldErrors>({});
  const [submitting, setSubmitting] = React.useState(false);
  const [requestError, setRequestError] = React.useState<string | null>(null);
  // See the note on the sign-in form: `submitting` is state and does not close
  // the window between two submits dispatched in the same render pass.
  const inFlight = React.useRef(false);
  const humanCheck = useHumanCheck("signup");
  const refs: FieldRefs = {
    display_name: React.useRef<HTMLInputElement>(null),
    email: React.useRef<HTMLInputElement>(null),
    password: React.useRef<HTMLInputElement>(null),
  };

  function validate() {
    const next: FieldErrors = {};
    if (!validDisplayName(fields.displayName)) next.display_name = strings.auth.register.invalidName;
    if (!asciiEmail(fields.email)) next.email = strings.auth.register.asciiEmail;
    else if (!validEmail(fields.email)) next.email = strings.auth.register.invalidEmail;
    if (!validPassword(fields.password)) next.password = strings.auth.register.invalidPassword;
    setErrors(next);
    focusFirstError(next, refs);
    return Object.keys(next).length === 0;
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    if (inFlight.current) return;
    setRequestError(null);
    if (!validate()) return;
    inFlight.current = true;
    setSubmitting(true);
    try {
      const accepted = await humanCheck.send((token) =>
        registerStudent(
          {
            display_name: fields.displayName,
            email: fields.email,
            password: fields.password,
            locale: "ar",
          },
          token,
        ),
      );
      setFields({ displayName: "", email: "", password: "" });
      // The verification screen is opened knowing which challenge it is about,
      // so it never asks for the email address again. The identifier travels in
      // the URL because it must survive a reload and the back button; the rest
      // of the non-secret context travels beside it in session storage.
      rememberChallenge(accepted.verification);
      const step = withReturnTo("/auth/verify-email", searchParams.get("returnTo"));
      const separator = step.includes("?") ? "&" : "?";
      router.push(
        `${step}${separator}${challengeParameter}=${encodeURIComponent(
          accepted.verification.challenge_id,
        )}`,
      );
    } catch (error) {
      if (error instanceof ProblemError && error.problem.errors?.length) {
        const backendErrors: FieldErrors = {};
        for (const violation of error.problem.errors) {
          const pointer = violation.pointer?.replace("#/", "");
          if (pointer === "display_name") {
            backendErrors.display_name = strings.auth.register.invalidName;
          } else if (pointer === "email") {
            // The form already refused an incomplete address, so this one is complete and malformed.
            backendErrors.email = strings.auth.register.malformedEmail;
          } else if (pointer === "password") {
            // The form already checked the length, so a refusal of a password that passes it is the
            // server's common-or-breached screen, and repeating the length rule would mislead.
            backendErrors.password = validPassword(fields.password)
              ? strings.auth.register.passwordRejected
              : strings.auth.register.invalidPassword;
          }
        }
        setErrors(backendErrors);
        focusFirstError(backendErrors, refs);
        // A generic banner on top of field messages that already name the
        // problem is two answers to one question, and the vaguer one is
        // louder. Only speak when nothing more precise was said.
        if (Object.keys(backendErrors).length > 0) return;
      }
      setRequestError(humanCheckMessage(error) ?? strings.auth.register.failed);
    } finally {
      inFlight.current = false;
      setSubmitting(false);
    }
  }

  return (
    <form className="space-y-5" onSubmit={submit} noValidate>
      {requestError ? <Alert tone="error" title={requestError} /> : null}
      <Field
        label={strings.auth.register.displayName}
        htmlFor="display-name"
        hint={strings.auth.register.displayHint}
        error={errors.display_name}
      >
        <Input
          id="display-name"
          ref={refs.display_name}
          autoComplete="name"
          value={fields.displayName}
          onChange={(event) => setFields({ ...fields, displayName: event.target.value })}
          aria-invalid={Boolean(errors.display_name)}
          aria-describedby={errors.display_name ? "display-name-error" : "display-name-hint"}
        />
      </Field>
      <Field label={strings.auth.register.email} htmlFor="email" error={errors.email}>
        <Input
          id="email"
          ref={refs.email}
          // Not type="email": the browser would rewrite a domain such as «masjİd» as xn--… before
          // the form sees it, and the reader would not be told why it is refused.
          type="text"
          inputMode="email"
          autoComplete="email"
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          dir="ltr"
          value={fields.email}
          onChange={(event) => setFields({ ...fields, email: event.target.value })}
          aria-invalid={Boolean(errors.email)}
          aria-describedby={errors.email ? "email-error" : undefined}
        />
      </Field>
      <Field
        label={strings.auth.register.password}
        htmlFor="password"
        hint={strings.auth.common.passwordRule}
        error={errors.password}
      >
        <PasswordInput
          id="password"
          ref={refs.password}
          autoComplete="new-password"
          // Stated to the browser and to assistive technology as well as to the
          // reader, and taken from the same constant `validPassword` enforces —
          // the form is `noValidate`, so this describes the rule rather than
          // policing it, and the localized refusal below stays the one the
          // reader is actually shown.
          minLength={passwordMinimum}
          value={fields.password}
          onChange={(event) => setFields({ ...fields, password: event.target.value })}
          aria-invalid={Boolean(errors.password)}
          aria-describedby={errors.password ? "password-error" : "password-hint"}
        />
      </Field>

      <WithHumanCheck box={humanCheck.box}>
        <Button type="submit" className="w-full" size="lg" disabled={submitting}>
          {submitting ? strings.auth.register.creating : strings.auth.register.create}
        </Button>
      </WithHumanCheck>
    </form>
  );
}
