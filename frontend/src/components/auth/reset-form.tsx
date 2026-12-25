"use client";

import * as React from "react";
import Link from "next/link";
import { AuthDone, AuthPage } from "@/components/auth/auth-page";
import { CodeStep, TextLink } from "@/components/auth/code-step";
import { EmailField } from "@/components/auth/email-field";
import { useHumanCheck, WithHumanCheck } from "@/components/auth/human-check";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { PasswordInput } from "@/components/ui/password-input";
import { completePasswordReset, proveResetCode, requestPasswordReset } from "@/lib/api/identity";
import { emailUntil } from "@/lib/api/http";
import { ProblemError } from "@/lib/api/problem";
import {
  accountMessage,
  dayFull,
  forgetCode,
  onePress,
  pendingCode,
  recallCode,
  rememberCode,
  type PendingCode,
} from "@/lib/identity/email-code";
import { withReturnTo } from "@/lib/identity/return-to";
import { clearSession } from "@/lib/identity/session";
import { useReturnTo } from "@/lib/identity/use-return-to";
import { emailMistake, passwordMinimum, passwordMistake, validPassword } from "@/lib/identity/validation";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.auth.recover;

type Step = "email" | "code" | "password" | "done";
const steps = ["email", "code", "password"] as const;

/**
 * «نسيت كلمة السر؟» (Reset artboard): the address, the code, the new password, on one page. What the page says is the same
 * for every address (FR-004). The right to change the password is in the page's memory only, so a reload in the last step
 * starts again.
 */
export function ResetForm() {
  const returnTo = useReturnTo();
  const [step, setStep] = React.useState<Step>("email");
  const [email, setEmail] = React.useState("");
  const [waiting, setWaiting] = React.useState<PendingCode | null>(null);
  const [said, setSaid] = React.useState<string | null>(null);
  const token = React.useRef<string | null>(null);
  const [ready, setReady] = React.useState(false);

  React.useEffect(() => {
    const kept = recallCode("reset");
    if (kept) {
      setWaiting(kept);
      setStep("code");
    }
    setReady(true);
  }, []);

  const keepWaiting = (next: PendingCode | null) => {
    if (next) rememberCode("reset", next);
    else forgetCode("reset");
    setWaiting(next);
  };
  const startAgain = (why: string | null) => {
    token.current = null;
    keepWaiting(null);
    setSaid(why);
    setStep("email");
  };

  const signIn = withReturnTo("/auth/login", returnTo);
  const done = step === "done";
  return (
    <AuthPage
      heading={done ? words.done.title : words.title}
      intro={done ? words.done.intro : words.intro}
      back={{ href: signIn, label: strings.auth.page.backToSignIn }}
    >
      <Steps step={step} />
      {step === "email" ? (
        <EmailStep
          ready={ready}
          email={email}
          onEmail={setEmail}
          said={said}
          onSaid={setSaid}
          signUp={withReturnTo("/auth/signup", returnTo)}
          onAsked={(asked) => {
            keepWaiting(asked);
            setStep("code");
          }}
        />
      ) : null}
      {step === "code" && waiting ? (
        <CodeStep
          purpose="reset"
          waiting={waiting}
          onWaiting={keepWaiting}
          prove={async (code) => {
            token.current = (await proveResetCode(waiting.id, code)).token;
            keepWaiting(null);
            setStep("password");
          }}
          onOver={() => startAgain(strings.auth.code.over)}
          onOtherEmail={() => startAgain(null)}
        />
      ) : null}
      {step === "password" ? (
        <PasswordStep
          save={async (password) => {
            await completePasswordReset(token.current!, password);
            token.current = null;
            // Every session of the account is over, the one of this browser too.
            clearSession();
            setStep("done");
          }}
          onOver={() => startAgain(strings.auth.code.over)}
        />
      ) : null}
      {done ? (
        <AuthDone title={words.done.changed} body={words.done.body}>
          <Button asChild size="lg" className="w-full">
            <Link href={signIn}>{words.done.signIn}</Link>
          </Button>
        </AuthDone>
      ) : null}
    </AuthPage>
  );
}

function Steps({ step }: { step: Step }) {
  const at = step === "done" ? steps.length : steps.indexOf(step);
  return (
    <ol aria-label={strings.auth.page.steps} className="mb-[18px] grid grid-cols-3 gap-1.5">
      {steps.map((id, index) => (
        <li key={id} aria-current={id === step ? "step" : undefined} className="flex flex-col gap-1.5">
          <span aria-hidden className={cn("h-1 rounded-full", index <= at ? "bg-primary" : "bg-border")} />
          <span className={cn("text-xs", id === step ? "font-semibold text-heading" : "text-muted-foreground")}>{words.steps[index]}</span>
        </li>
      ))}
    </ol>
  );
}

function EmailStep({
  ready,
  email,
  onEmail,
  said,
  onSaid,
  signUp,
  onAsked,
}: {
  ready: boolean;
  email: string;
  onEmail: (email: string) => void;
  said: string | null;
  onSaid: (said: string | null) => void;
  signUp: string;
  onAsked: (waiting: PendingCode) => void;
}) {
  const [wrong, setWrong] = React.useState<string | null>(null);
  const [full, setFull] = React.useState<string | null>(null);
  const [sending, setSending] = React.useState(false);
  const field = React.useRef<HTMLInputElement>(null);
  const press = React.useRef(onePress());
  const humanCheck = useHumanCheck("reset", ready);

  React.useEffect(() => {
    // What was typed before the page became interactive is in the field and nowhere else.
    if (field.current?.value) onEmail(field.current.value);
    emailUntil().then((until) => setFull(until && dayFull(until)), () => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once
  }, []);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    void press.current(async () => {
      onSaid(null);
      const mistake = emailMistake(email);
      setWrong(mistake);
      if (mistake) return field.current?.focus();
      setSending(true);
      try {
        onAsked(pendingCode(await humanCheck.send((token) => requestPasswordReset(email, token))));
      } catch (error) {
        if (error instanceof ProblemError && error.problem.code === "VALIDATION_FAILED") {
          setWrong(strings.public.ask.wrong.email);
          field.current?.focus();
        } else onSaid(accountMessage(error));
      } finally {
        setSending(false);
      }
    });
  };

  return (
    <form className="flex flex-col gap-3.5 no-js:hidden" onSubmit={submit} noValidate data-testid="reset-email">
      {full && !said ? <Alert tone="info" title={full} /> : null}
      <EmailField id="email" ref={field} value={email} onChange={onEmail} error={wrong ?? undefined} marked={false} />
      {said ? <Alert tone="error" title={said} /> : null}
      <WithHumanCheck box={humanCheck.box}>
        <Button type="submit" size="lg" className="w-full" disabled={sending}>
          {sending ? words.sending : words.send}
        </Button>
      </WithHumanCheck>
      <div className="text-[13px] leading-[1.7] text-muted-foreground">
        <p>{words.silent}</p>
        <p className="mt-1">
          {words.noAccount.before}
          <TextLink href={signUp}>{words.noAccount.link}</TextLink>
          {words.noAccount.after}
        </p>
      </div>
    </form>
  );
}

function PasswordStep({ save, onOver }: { save: (password: string) => Promise<void>; onOver: () => void }) {
  const [password, setPassword] = React.useState("");
  const [repeated, setRepeated] = React.useState("");
  const [wrong, setWrong] = React.useState<{ password?: string; repeated?: string }>({});
  const [said, setSaid] = React.useState<string | null>(null);
  const [saving, setSaving] = React.useState(false);
  const first = React.useRef<HTMLInputElement>(null);
  const second = React.useRef<HTMLInputElement>(null);
  const press = React.useRef(onePress());
  React.useEffect(() => first.current?.focus(), []);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    void press.current(async () => {
      setSaid(null);
      const mistake = passwordMistake(password);
      const differs = !mistake && password !== repeated;
      setWrong({ password: mistake ?? undefined, repeated: differs ? strings.auth.common.passwordMismatch : undefined });
      if (mistake) return first.current?.focus();
      if (differs) return second.current?.focus();
      setSaving(true);
      try {
        await save(password);
      } catch (error) {
        setSaving(false);
        const code = error instanceof ProblemError ? error.problem.code : null;
        if (code === "TOKEN_INVALID") return onOver();
        if (code === "VALIDATION_FAILED") {
          setWrong({ password: strings.auth.common.passwordEasy });
          first.current?.focus();
        } else setSaid(accountMessage(error));
      }
    });
  };

  const short = password !== "" && !validPassword(password);
  return (
    <form className="flex flex-col gap-3.5" onSubmit={submit} noValidate data-testid="reset-password">
      <Field
        label={words.next}
        htmlFor="new-password"
        hint={short ? strings.auth.common.passwordStillShort : strings.auth.common.passwordRule}
        unfinished={short}
        error={wrong.password}
      >
        <PasswordInput
          id="new-password"
          ref={first}
          autoComplete="new-password"
          minLength={passwordMinimum}
          value={password}
          onChange={(event) => {
            setPassword(event.target.value);
            setWrong((now) => ({ ...now, password: undefined }));
          }}
          aria-invalid={wrong.password ? true : undefined}
          aria-describedby={wrong.password ? "new-password-error" : "new-password-hint"}
        />
      </Field>
      <Field label={words.repeat} htmlFor="new-password-again" error={wrong.repeated}>
        <PasswordInput
          id="new-password-again"
          ref={second}
          autoComplete="new-password"
          value={repeated}
          onChange={(event) => setRepeated(event.target.value)}
          aria-invalid={wrong.repeated ? true : undefined}
          aria-describedby={wrong.repeated ? "new-password-again-error" : undefined}
        />
      </Field>
      {said ? <Alert tone="error" title={said} /> : null}
      <Button type="submit" size="lg" className="w-full" disabled={saving}>
        {saving ? words.saving : words.save}
      </Button>
      <p className="text-[13px] leading-[1.7] text-muted-foreground">{words.everywhere}</p>
    </form>
  );
}
