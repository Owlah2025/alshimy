"use client";

import { useRouter } from "next/navigation";
import * as React from "react";
import { useAction } from "@/components/admin/use-action";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { confirmSession, deleteStudent, sessionCSRFToken } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import { leaveAccount } from "@/lib/identity/account-mark";
import { noteDeleted } from "@/lib/identity/deleted-note";
import { accountMessage } from "@/lib/identity/email-code";
import { clearSession } from "@/lib/identity/session";
import { noteSignOutFrom } from "@/lib/identity/surface-access";
import { strings } from "@/lib/strings";

const words = strings.account.remove;

/** «امسح حسابي» at the end of the page, and its window, which always asks for the password (US11 of spec 007; FR-012). */
export function DeleteAccount({ running, className }: { running: boolean; className: string }) {
  const router = useRouter();
  const id = React.useId();
  const [asking, setAsking] = React.useState(false);
  const [password, setPassword] = React.useState("");
  const [wrong, setWrong] = React.useState(false);
  const input = React.useRef<HTMLInputElement>(null);
  const { run, busy, error, setError } = useAction();

  const show = (open: boolean) => {
    // What was sent cannot be taken back, so the window stays until the answer is there.
    if (busy) return;
    setPassword("");
    setWrong(false);
    setError(null);
    setAsking(open);
  };

  const remove = () =>
    run(async () => {
      setWrong(false);
      try {
        await confirmSession(password);
      } catch (failure) {
        if (!(failure instanceof ProblemError && failure.problem.code === "AUTHENTICATION_FAILED")) throw failure;
        setWrong(true);
        setPassword("");
        input.current?.focus();
        return;
      }
      // Only now, so that a wrong password does not stop the lesson.
      await leaveAccount();
      await deleteStudent(await sessionCSRFToken());
      noteSignOutFrom(window.location.pathname);
      noteDeleted();
      clearSession();
      router.replace("/");
    });

  return (
    <>
      <button type="button" className={className} onClick={() => show(true)}>
        {words.open}
      </button>
      <ConfirmDialog
        open={asking}
        onOpenChange={show}
        title={words.title}
        body={words.body}
        confirmLabel={busy ? words.busy : words.confirm}
        cancelLabel={strings.account.cancel}
        busy={busy}
        confirmDisabled={password === ""}
        error={error ? accountMessage(error) : null}
        testID="delete-account"
        onConfirm={() => void remove()}
      >
        {running ? <p className="mb-3 rounded-md bg-badge-ongoing px-3 py-2 text-small text-badge-ongoing-foreground">{words.running}</p> : null}
        <form
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            if (password !== "") void remove();
          }}
        >
          <Field announceError label={words.password} htmlFor={id} error={wrong ? words.wrong : undefined}>
            <Input
              id={id}
              ref={input}
              type="password"
              dir="ltr"
              autoComplete="current-password"
              aria-invalid={wrong || undefined}
              aria-describedby={wrong ? `${id}-error` : undefined}
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
          </Field>
        </form>
      </ConfirmDialog>
    </>
  );
}
