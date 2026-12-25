"use client";

import * as React from "react";
import Link from "next/link";
import { Mail } from "lucide-react";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { askForAnotherCode } from "@/lib/api/identity";
import { serverNow } from "@/lib/api/http";
import { countOf } from "@/lib/formatters/count";
import {
  clock,
  CODE_LENGTH,
  codeRefusal,
  digitsOf,
  onePress,
  pendingCode,
  secondsUntil,
  type CodePurpose,
  type PendingCode,
} from "@/lib/identity/email-code";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.auth.code;

/**
 * The step with the code (Auth and Reset artboards). It looks and answers the same for an address with an account and for one
 * without: neither the page nor the server says which it is (D1, FR-004).
 */
export function CodeStep({
  purpose,
  waiting,
  onWaiting,
  prove,
  onOver,
  onOtherEmail,
  known,
}: {
  purpose: CodePurpose;
  waiting: PendingCode;
  /** The form has another code, or fewer tries. */
  onWaiting: (waiting: PendingCode) => void;
  /** Sends the code. It throws what the server refused. */
  prove: (code: string) => Promise<void>;
  /** The form itself is over: it starts from the beginning. */
  onOver: () => void;
  onOtherEmail: () => void;
  /** Where somebody goes whose address has an account already (D1). */
  known?: { signIn: string; reset: string };
}) {
  const [code, setCode] = React.useState("");
  const [said, setSaid] = React.useState<string | null>(waiting.left === 0 ? words.stopped : null);
  const [asked, setAsked] = React.useState(false);
  const [stopped, setStopped] = React.useState(waiting.left === 0);
  const [busy, setBusy] = React.useState<"proving" | "asking" | null>(null);
  const [wait, setWait] = React.useState(() => secondsUntil(waiting.resendAt, serverNow()));
  const input = React.useRef<HTMLInputElement>(null);
  const press = React.useRef(onePress());
  /** The sixth digit sends by itself, once for each code: whoever corrects a digit presses the button. */
  const sentItself = React.useRef(false);

  React.useEffect(() => input.current?.focus(), []);
  React.useEffect(() => {
    const tick = () => setWait(secondsUntil(waiting.resendAt, serverNow()));
    tick();
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  }, [waiting.resendAt]);

  const send = (digits: string) =>
    press.current(async () => {
      setAsked(false);
      if (digits.length < CODE_LENGTH) {
        setSaid(words.six);
        input.current?.focus();
        return;
      }
      setSaid(null);
      setBusy("proving");
      try {
        await prove(digits);
        return;
      } catch (error) {
        const refusal = codeRefusal(error);
        if (refusal.kind === "over") return onOver();
        if (refusal.kind === "says") setSaid(refusal.text);
        else {
          setCode("");
          // The answer is one for a wrong code and an old one. Whether it was old the page knows itself.
          const left = refusal.kind === "wrong" && secondsUntil(waiting.expiresAt, serverNow()) > 0 ? Math.max(0, waiting.left - 1) : 0;
          onWaiting({ ...waiting, left });
          setStopped(left === 0);
          setSaid(left === 0 ? words.stopped : words.wrong(countOf(left, "attempt")));
        }
        input.current?.focus();
      }
      setBusy(null);
    });

  const askAgain = () =>
    press.current(async () => {
      setSaid(null);
      setAsked(false);
      setBusy("asking");
      try {
        onWaiting(pendingCode(await askForAnotherCode(waiting.id), waiting));
        sentItself.current = false;
        setCode("");
        setStopped(false);
        setAsked(true);
        input.current?.focus();
      } catch (error) {
        const refusal = codeRefusal(error);
        if (refusal.kind === "over") return onOver();
        if (refusal.kind === "soon") onWaiting({ ...waiting, resendAt: new Date(serverNow() + refusal.seconds * 1000).toISOString() });
        else setSaid(refusal.kind === "says" ? refusal.text : strings.content.errors.connection);
      }
      setBusy(null);
    });

  const change = (typed: string) => {
    const digits = digitsOf(typed);
    setCode(digits);
    if (digits.length === CODE_LENGTH && !sentItself.current && !stopped) {
      sentItself.current = true;
      void send(digits);
    }
  };

  const reset = purpose === "reset";
  const masked = waiting.masked ? (
    <bdi dir="ltr" data-testid="code-masked">
      {waiting.masked}
    </bdi>
  ) : null;
  return (
    <div data-testid="code-step">
      <div className={cn("text-center", reset ? "pt-1" : "pt-2")}>
        {reset ? null : (
          <span className="mx-auto mb-3 flex size-14 items-center justify-center rounded-full bg-badge-category text-badge-category-foreground">
            <Mail className="size-[26px]" strokeWidth={1.75} aria-hidden />
          </span>
        )}
        <p className="text-[17px] font-semibold text-heading">{reset ? words.resetTitle : words.sent}</p>
        <p className="mt-1 text-sm text-nav-muted">
          {reset ? (
            (masked ?? words.toYours)
          ) : (
            <>
              {masked ? words.to : words.toYours}
              {masked}. {words.lasts}
            </>
          )}
        </p>
      </div>

      <form
        className="mt-5"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          void send(code);
        }}
      >
        <label htmlFor="code" className="sr-only">
          {reset ? words.resetLabel : words.label}
        </label>
        {/* One field, drawn as six boxes: a screen reader, a paste and the phone's own suggestion meet a single one. */}
        <div dir="ltr" className="group relative">
          <div aria-hidden className="grid grid-cols-6 gap-2">
            {Array.from({ length: CODE_LENGTH }, (_, place) => (
              <span
                key={place}
                className={cn(
                  "flex h-14 items-center justify-center rounded-md border bg-card text-2xl font-semibold text-heading",
                  code[place] ? "border-primary" : "border-input",
                  place === Math.min(code.length, CODE_LENGTH - 1) &&
                    "group-focus-within:ring-2 group-focus-within:ring-ring group-focus-within:ring-offset-1 group-focus-within:ring-offset-background",
                )}
              >
                {code[place]}
              </span>
            ))}
          </div>
          <input
            id="code"
            ref={input}
            type="text"
            inputMode="numeric"
            autoComplete="one-time-code"
            autoCorrect="off"
            spellCheck={false}
            value={code}
            onChange={(event) => change(event.target.value)}
            // The caret is not drawn, so it stays behind the last digit.
            onSelect={({ currentTarget: field }) => {
              const end = field.value.length;
              if (field.selectionStart === field.selectionEnd && field.selectionEnd !== end) field.setSelectionRange(end, end);
            }}
            aria-invalid={said ? true : undefined}
            aria-describedby={said ? "code-error" : undefined}
            className="absolute inset-0 size-full rounded-md bg-transparent text-base text-transparent caret-transparent opacity-0 outline-none"
          />
        </div>
        <div className="empty:hidden mt-3" role="alert" id="code-error">
          {said ? <p className="text-sm font-medium text-destructive">{said}</p> : null}
        </div>
        <Button type="submit" size="lg" className="mt-5 w-full" disabled={busy !== null || stopped}>
          {busy === "proving" ? words.submitting : words.submit}
        </Button>
      </form>

      <div className="mt-3 flex flex-col items-center text-center text-[13px] leading-[1.7] text-muted-foreground">
        {asked ? (
          <div className="mb-2 w-full text-start">
            <Alert tone="info" title={words.sentAgain} />
          </div>
        ) : null}
        {wait > 0 ? (
          <p data-testid="code-wait">{reset ? words.resetAgainIn(clock(wait)) : words.againIn(clock(wait))}</p>
        ) : (
          <Button type="button" variant="secondary" size="sm" onClick={askAgain} disabled={busy !== null}>
            {busy === "asking" ? words.sending : words.again}
          </Button>
        )}
        <p className="mt-3">{words.spam}</p>
        {known ? (
          <p className="mt-1">
            {words.known.before}
            <TextLink href={known.signIn}>{words.known.signIn}</TextLink>
            {words.known.or}
            <TextLink href={known.reset}>{words.known.reset}</TextLink>
            {words.known.after}
          </p>
        ) : null}
        <Button type="button" variant="ghost" size="sm" className="mt-1" onClick={onOtherEmail} disabled={busy !== null}>
          {words.otherEmail}
        </Button>
      </div>
    </div>
  );
}

/** A link inside a sentence. */
export function TextLink({ href, children }: { href: string; children: React.ReactNode }) {
  return (
    <Link href={href} className="rounded-sm font-medium text-primary underline underline-offset-4 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
      {children}
    </Link>
  );
}
