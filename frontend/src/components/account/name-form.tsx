"use client";

import * as React from "react";
import { NameField } from "@/components/auth/name-field";
import { Alert } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { renameStudent, sessionCSRFToken, type StudentProfile } from "@/lib/api/identity";
import { ProblemError } from "@/lib/api/problem";
import { accountMessage, onePress } from "@/lib/identity/email-code";
import { cleanName, nameMistake } from "@/lib/identity/full-name";
import { renameInSession } from "@/lib/identity/session";
import { strings } from "@/lib/strings";

const words = strings.account;

/** The own name as three words: in «حسابي», and before an exam for a name of before (D9, D12; BR-A2, BR-A3). It takes the focus. */
export function NameForm({ initial, onSaved, onLocked, onCancel }: {
  initial: string;
  onSaved: (profile: StudentProfile) => void;
  /** Somebody locked it meanwhile. */
  onLocked: () => void;
  /** Without it there is no way back from here. */
  onCancel?: () => void;
}) {
  const [name, setName] = React.useState(initial);
  const [refused, setRefused] = React.useState(false);
  const [said, setSaid] = React.useState<string | null>(null);
  const [saving, setSaving] = React.useState(false);
  const field = React.useRef<HTMLInputElement>(null);
  const press = React.useRef(onePress());
  React.useEffect(() => field.current?.focus(), []);

  const save = (event: React.FormEvent) => {
    event.preventDefault();
    void press.current(async () => {
      setSaid(null);
      if (nameMistake(name)) {
        setRefused(true);
        field.current?.focus();
        return;
      }
      setSaving(true);
      try {
        const next = await renameStudent(cleanName(name), await sessionCSRFToken());
        renameInSession(next.name);
        onSaved(next);
      } catch (error) {
        const code = error instanceof ProblemError ? error.problem.code : null;
        if (code === "NAME_LOCKED") onLocked();
        else if (code === "VALIDATION_FAILED") {
          setRefused(true);
          field.current?.focus();
        } else setSaid(accountMessage(error));
      } finally {
        setSaving(false);
      }
    });
  };

  return (
    <form onSubmit={save} noValidate className="mt-3 flex flex-col gap-3" data-testid="account-name-form">
      <NameField ref={field} value={name} onChange={setName} refused={refused} />
      <div role="alert" className="empty:hidden">
        {refused && nameMistake(name) ? <p className="text-[13px] text-destructive">{strings.auth.signup.noName}</p> : null}
      </div>
      {said ? <Alert tone="error" title={said} /> : null}
      <div className="flex gap-2.5">
        <Button type="submit" disabled={saving}>
          {saving ? words.saving : words.save}
        </Button>
        {onCancel ? (
          <Button type="button" variant="ghost" disabled={saving} onClick={onCancel}>
            {words.cancel}
          </Button>
        ) : null}
      </div>
    </form>
  );
}
