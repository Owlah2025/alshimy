"use client";

import * as React from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useHumanCheck, WithHumanCheck } from "@/components/auth/human-check";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { requestEmailVerification } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import { humanCheckMessage } from "@/lib/identity/human-check";
import { asciiEmail, validEmail } from "@/lib/identity/validation";
import { strings } from "@/lib/strings";
import { withReturnTo } from "@/lib/identity/return-to";
import {
  challengeParameter,
  rememberChallenge,
} from "@/lib/identity/verification-challenge";

export function VerificationRequestForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [email, setEmail] = React.useState("");
  const [error, setError] = React.useState<string | null>(null);
  const [accepted, setAccepted] = React.useState(false);
  const [submitting, setSubmitting] = React.useState(false);
  const emailRef = React.useRef<HTMLInputElement>(null);
  const humanCheck = useHumanCheck("verify");

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setError(null);
    setAccepted(false);
    if (!asciiEmail(email) || !validEmail(email)) {
      setError(asciiEmail(email) ? strings.auth.register.invalidEmail : strings.auth.register.asciiEmail);
      emailRef.current?.focus();
      return;
    }
    setSubmitting(true);
    try {
      const accepted = await humanCheck.send((token) => requestEmailVerification(email, token));
      setEmail("");
      setAccepted(true);
      // The response carries a challenge whether or not the address was
      // eligible, which is what keeps this route from confirming that an
      // account exists. Continuing to the code screen is therefore the same
      // navigation in both cases; an ineligible address simply never matches.
      rememberChallenge(accepted.verification);
      const step = withReturnTo("/auth/verify-email", searchParams.get("returnTo"));
      const separator = step.includes("?") ? "&" : "?";
      router.push(
        `${step}${separator}${challengeParameter}=${encodeURIComponent(
          accepted.verification.challenge_id,
        )}`,
      );
    } catch (caught) {
      const checkFailed = humanCheckMessage(caught);
      if (checkFailed) {
        setError(checkFailed);
      } else if (caught instanceof ProblemError && caught.problem.code === "RATE_LIMITED") {
        setError(strings.auth.verify.limited);
      } else if (
        caught instanceof ProblemError &&
        [
          "RATE_LIMITING_UNAVAILABLE",
          "TRANSACTIONAL_DELIVERY_UNAVAILABLE",
        ].includes(caught.problem.code)
      ) {
        setError(strings.auth.verify.unavailable);
      } else if (caught instanceof ProblemError && caught.problem.errors?.some(({ pointer }) => pointer === "#/email")) {
        setError(strings.auth.register.malformedEmail);
      } else {
        setError(strings.auth.register.failed);
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <form className="space-y-5" onSubmit={submit} noValidate>
      {accepted ? (
        <Alert tone="success" title={strings.auth.verify.acceptedTitle}>
          {strings.auth.verify.acceptedBody}
        </Alert>
      ) : null}
      {error ? <Alert tone="error" title={error} /> : null}
      <Field label={strings.auth.verify.email} htmlFor="verification-email">
        <Input
          id="verification-email"
          ref={emailRef}
          // Not type="email", for the reason in the sign-up form.
          type="text"
          inputMode="email"
          autoComplete="email"
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          dir="ltr"
          value={email}
          onChange={(event) => setEmail(event.target.value)}
        />
      </Field>
      <WithHumanCheck box={humanCheck.box}>
        <Button type="submit" className="w-full" size="lg" disabled={submitting}>
          {submitting ? strings.auth.verify.sending : strings.auth.verify.send}
        </Button>
      </WithHumanCheck>
    </form>
  );
}
