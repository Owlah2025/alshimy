"use client";

import * as React from "react";
import Link from "next/link";
import { AuthDone, AuthPage, AuthTabs } from "@/components/auth/auth-page";
import { CodeStep } from "@/components/auth/code-step";
import { EmailField } from "@/components/auth/email-field";
import { useHumanCheck, WithHumanCheck } from "@/components/auth/human-check";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { PasswordInput } from "@/components/ui/password-input";
import { proveSignUpCode, signUp } from "@/lib/api/identity";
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
import { cleanName, firstName, nameMistake, nameWords, onlyMarks } from "@/lib/identity/full-name";
import { neutralRoot, roleRoot, withReturnTo } from "@/lib/identity/return-to";
import { enterSession, type AuthenticatedSession } from "@/lib/identity/session";
import { useReturnTo } from "@/lib/identity/use-return-to";
import { useGoOnWhenSignedIn } from "@/lib/identity/use-signed-in";
import { emailMistake, passwordMinimum, passwordMistake } from "@/lib/identity/validation";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.auth.signup;

const fieldOrder = ["name", "email", "password"] as const;
type FieldName = (typeof fieldOrder)[number];
/** The name says what is wrong with it under the field itself, while somebody types. */
type Wrong = { name?: true; email?: string; password?: string };

/**
 * «حساب جديد» (Auth artboard): the form, the code in the same page, and the welcome. The account exists only after the code,
 * and it gets the name and the password of this form (FR-001). The password leaves the page's memory when the form is sent.
 */
export function SignupForm() {
  const returnTo = useReturnTo();
  useGoOnWhenSignedIn();
  const [fields, setFields] = React.useState<Record<FieldName, string>>({ name: "", email: "", password: "" });
  const [wrong, setWrong] = React.useState<Wrong>({});
  const [said, setSaid] = React.useState<string | null>(null);
  const [full, setFull] = React.useState<string | null>(null);
  const [submitting, setSubmitting] = React.useState(false);
  const [waiting, setWaiting] = React.useState<PendingCode | null>(null);
  const [entered, setEntered] = React.useState<AuthenticatedSession | null>(null);
  /** Until the page knows whether a code is waited for, no check is made that nobody will use. */
  const [ready, setReady] = React.useState(false);
  const [focusOn, setFocusOn] = React.useState<FieldName | null>(null);
  const press = React.useRef(onePress());
  const controls = {
    name: React.useRef<HTMLInputElement>(null),
    email: React.useRef<HTMLInputElement>(null),
    password: React.useRef<HTMLInputElement>(null),
  };
  const humanCheck = useHumanCheck("signup", ready && !waiting && !entered);

  React.useEffect(() => {
    // The page was closed or loaded again while somebody looked for the email.
    setWaiting(recallCode("signup"));
    setReady(true);
    // What was typed before the page became interactive is in the fields and nowhere else.
    const typed = Object.fromEntries(fieldOrder.map((name) => [name, controls[name].current?.value ?? ""])) as typeof fields;
    if (Object.values(typed).some(Boolean)) setFields(typed);
    emailUntil().then((until) => setFull(until && dayFull(until)), () => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, and the refs do not change
  }, []);
  React.useEffect(() => {
    if (!focusOn) return;
    controls[focusOn].current?.focus();
    setFocusOn(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the refs do not change
  }, [focusOn]);

  const change = (name: FieldName) => (value: string) => setFields((now) => ({ ...now, [name]: value }));
  const showWrong = (found: Wrong) => {
    setWrong(found);
    setFocusOn(fieldOrder.find((name) => found[name]) ?? null);
  };
  const keepWaiting = (next: PendingCode | null) => {
    if (next) rememberCode("signup", next);
    else forgetCode("signup");
    setWaiting(next);
  };
  const backToForm = (why: string | null) => {
    keepWaiting(null);
    setSaid(why);
    setFocusOn("email");
  };

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    void press.current(async () => {
      setSaid(null);
      const found: Wrong = {
        name: nameMistake(fields.name) ? true : undefined,
        email: emailMistake(fields.email) ?? undefined,
        password: passwordMistake(fields.password) ?? undefined,
      };
      showWrong(found);
      if (fieldOrder.some((name) => found[name])) return;
      setSubmitting(true);
      try {
        const challenge = await humanCheck.send((token) =>
          signUp({ full_name: cleanName(fields.name), email: fields.email, password: fields.password }, token),
        );
        change("password")("");
        keepWaiting(pendingCode(challenge));
      } catch (error) {
        const refused = refusedFields(error);
        if (refused) showWrong(refused);
        else setSaid(accountMessage(error));
      } finally {
        setSubmitting(false);
      }
    });
  };

  const back = { href: "/", label: strings.auth.page.backHome };
  if (entered) {
    const account = roleRoot(entered.role) ?? neutralRoot;
    const goOn = returnTo && returnTo.split(/[?#]/)[0] !== account ? returnTo : null;
    return (
      <AuthPage heading={words.done.title} intro={words.intro} back={back}>
        <AuthDone title={words.done.hello(firstName(entered.display_name))} body={words.done.body}>
          {goOn ? (
            <Button asChild size="lg" className="w-full">
              <Link href={goOn}>{/^\/exams\//.test(goOn) ? words.done.exam : words.done.back}</Link>
            </Button>
          ) : null}
          <Button asChild size="lg" variant={goOn ? "secondary" : "primary"} className="w-full">
            <Link href={account}>{words.done.account}</Link>
          </Button>
        </AuthDone>
      </AuthPage>
    );
  }
  if (waiting) {
    return (
      <AuthPage heading={words.title} intro={words.intro} back={back}>
        <CodeStep
          purpose="signup"
          waiting={waiting}
          onWaiting={keepWaiting}
          prove={async (code) => {
            const session = await proveSignUpCode(waiting.id, code);
            forgetCode("signup");
            enterSession(session);
            setEntered(session);
          }}
          onOver={() => backToForm(strings.auth.code.over)}
          onOtherEmail={() => backToForm(null)}
          known={{ signIn: withReturnTo("/auth/login", returnTo), reset: withReturnTo("/auth/reset", returnTo) }}
        />
      </AuthPage>
    );
  }

  const name = nameHint(fields.name);
  return (
    <AuthPage heading={words.title} intro={words.intro} back={back}>
      <AuthTabs here="signup" signup={withReturnTo("/auth/signup", returnTo)} login={withReturnTo("/auth/login", returnTo)} />
      <form className="mt-4 flex flex-col gap-3.5 no-js:hidden" onSubmit={submit} noValidate data-testid="signup-form">
        {full && !said ? <Alert tone="info" title={full} /> : null}
        <Field
          label={words.name}
          htmlFor="full-name"
          required
          hint={name.red ? undefined : name.text}
          goodNews={name.fits}
          unfinished={!name.fits && fields.name.trim() !== ""}
          error={name.red ? name.text : undefined}
        >
          <Input
            id="full-name"
            ref={controls.name}
            autoComplete="name"
            required
            className={cn("font-display text-[19px]", name.fits && "border-sh-success dark:border-badge-completed-foreground")}
            value={fields.name}
            onChange={(event) => change("name")(event.target.value)}
            aria-invalid={wrong.name && !name.fits ? true : undefined}
            aria-describedby={name.red ? "full-name-error" : "full-name-hint"}
          />
        </Field>
        <EmailField id="email" ref={controls.email} value={fields.email} onChange={change("email")} error={wrong.email} />
        <Field label={words.password} htmlFor="password" required hint={strings.auth.common.passwordRule} error={wrong.password}>
          <PasswordInput
            id="password"
            ref={controls.password}
            autoComplete="new-password"
            required
            minLength={passwordMinimum}
            value={fields.password}
            onChange={(event) => change("password")(event.target.value)}
            aria-invalid={wrong.password ? true : undefined}
            aria-describedby={wrong.password ? "password-error" : "password-hint"}
          />
        </Field>
        {said ? <Alert tone="error" title={said} /> : null}
        <WithHumanCheck box={humanCheck.box}>
          <Button type="submit" size="lg" className="w-full" disabled={submitting}>
            {submitting ? words.submitting : words.submit}
          </Button>
        </WithHumanCheck>
        <div role="alert" className="empty:hidden">
          {wrong.name && !name.fits ? <p className="text-[13px] text-destructive">{words.noName}</p> : null}
        </div>
      </form>
    </AuthPage>
  );
}

/** What stands under the name while it is typed. */
function nameHint(typed: string): { text: string; fits?: true; red?: true } {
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

/** The fields that the server refused, or null when it said something else. */
function refusedFields(error: unknown): Wrong | null {
  if (!(error instanceof ProblemError) || error.problem.code !== "VALIDATION_FAILED") return null;
  const found: Wrong = {};
  for (const { pointer } of error.problem.errors ?? []) {
    if (pointer === "#/full_name") found.name = true;
    else if (pointer === "#/email") found.email = strings.public.ask.wrong.email;
    // Its length was looked at before it was sent.
    else if (pointer === "#/password") found.password = strings.auth.common.passwordEasy;
  }
  return Object.keys(found).length > 0 ? found : null;
}
