"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { AuthPage, AuthTabs } from "@/components/auth/auth-page";
import { TextLink } from "@/components/auth/code-step";
import { EmailField } from "@/components/auth/email-field";
import { useHumanCheck, WithHumanCheck } from "@/components/auth/human-check";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { PasswordInput } from "@/components/ui/password-input";
import { createSession } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import { accountMessage, onePress } from "@/lib/identity/email-code";
import { enter } from "@/lib/identity/enter";
import { postAuthenticationDestination, withReturnTo } from "@/lib/identity/return-to";
import { enterSession } from "@/lib/identity/session";
import { usePageSearch, useReturnTo } from "@/lib/identity/use-return-to";
import { useGoOnWhenSignedIn } from "@/lib/identity/use-signed-in";
import { emailMistake } from "@/lib/identity/validation";
import { strings } from "@/lib/strings";

const words = strings.auth.login;

const fieldOrder = ["email", "password"] as const;
type FieldName = (typeof fieldOrder)[number];
type Fields = Record<FieldName, string>;

/** Why somebody was sent here: a session that is over is a note, not a mistake of theirs. */
function noticeFor(reason: string | null): { title: string; body: string } | null {
  const texts = strings.auth.session;
  switch (reason) {
    case "expired":
      return { title: texts.expiredTitle, body: texts.expiredBody };
    case "replaced":
      return { title: texts.replacedTitle, body: texts.replacedBody };
    case "reuse":
      return { title: texts.reuseTitle, body: texts.reuseBody };
    case "signed-out":
      return { title: texts.signedOutTitle, body: texts.signedOutBody };
    default:
      return null;
  }
}

/** «تسجيل الدخول» (Auth artboard), for students and admins. */
export function LoginForm() {
  const router = useRouter();
  const returnTo = useReturnTo();
  const notice = noticeFor(usePageSearch().get("reason"));
  useGoOnWhenSignedIn();
  const [fields, setFields] = React.useState<Fields>({ email: "", password: "" });
  const [wrong, setWrong] = React.useState<Partial<Fields>>({});
  const [said, setSaid] = React.useState<string | null>(null);
  const [submitting, setSubmitting] = React.useState(false);
  const press = React.useRef(onePress());
  const controls = { email: React.useRef<HTMLInputElement>(null), password: React.useRef<HTMLInputElement>(null) };
  const humanCheck = useHumanCheck("signin");

  // What was typed, or filled in by the browser, before the page became interactive is in the fields and nowhere else.
  React.useEffect(() => {
    const typed = { email: controls.email.current?.value ?? "", password: controls.password.current?.value ?? "" };
    if (typed.email || typed.password) setFields(typed);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, and the refs do not change
  }, []);

  const change = (name: FieldName) => (value: string) => setFields((now) => ({ ...now, [name]: value }));

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    void press.current(async () => {
      setSaid(null);
      const found: Partial<Fields> = {
        email: emailMistake(fields.email) ?? undefined,
        password: fields.password === "" ? words.noPassword : undefined,
      };
      setWrong(found);
      const first = fieldOrder.find((name) => found[name]);
      if (first) return controls[first].current?.focus();
      setSubmitting(true);
      try {
        const session = await humanCheck.send((token) => createSession(fields.email, fields.password, token));
        // It must not sit in memory behind the next page.
        change("password")("");
        enterSession(session);
        // Whoever has to change the password first goes there, and to `returnTo` after it.
        enter(postAuthenticationDestination(session.role, returnTo, session.password_change_required === true), router);
      } catch (error) {
        if (error instanceof ProblemError && ["AUTHENTICATION_FAILED", "VALIDATION_FAILED"].includes(error.problem.code)) {
          setSaid(words.failed);
          change("password")("");
          controls.password.current?.focus();
        } else {
          // Nothing was wrong with the password, so it does not have to be typed again.
          setSaid(accountMessage(error));
        }
      } finally {
        setSubmitting(false);
      }
    });
  };

  return (
    <AuthPage heading={words.title} intro={strings.auth.signup.intro} back={{ href: "/", label: strings.auth.page.backHome }}>
      <AuthTabs here="login" signup={withReturnTo("/auth/signup", returnTo)} login={withReturnTo("/auth/login", returnTo)} />
      <form className="mt-4 flex flex-col gap-3.5 no-js:hidden" onSubmit={submit} noValidate data-testid="login-form">
        {notice ? (
          <Alert tone="info" title={notice.title}>
            {notice.body}
          </Alert>
        ) : null}
        <EmailField id="email" ref={controls.email} value={fields.email} onChange={change("email")} error={wrong.email} />
        <div className="flex flex-col gap-1.5">
          <Field label={strings.auth.signup.password} htmlFor="password" required error={wrong.password}>
            <PasswordInput
              id="password"
              ref={controls.password}
              autoComplete="current-password"
              required
              value={fields.password}
              onChange={(event) => change("password")(event.target.value)}
              aria-invalid={wrong.password ? true : undefined}
              aria-describedby={wrong.password ? "password-error" : undefined}
            />
          </Field>
          <p className="text-[13px]">
            <TextLink href={withReturnTo("/auth/reset", returnTo)}>{words.forgot}</TextLink>
          </p>
        </div>
        {said ? <Alert tone="error" title={said} /> : null}
        <WithHumanCheck box={humanCheck.box}>
          <Button type="submit" size="lg" className="w-full" disabled={submitting}>
            {submitting ? words.submitting : words.submit}
          </Button>
        </WithHumanCheck>
      </form>
    </AuthPage>
  );
}
