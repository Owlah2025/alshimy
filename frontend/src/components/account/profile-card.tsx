"use client";

import * as React from "react";
import { Lock } from "lucide-react";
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

/** The letter, the name and the address of a student, and correcting the name while it is open (Account artboard, D9; BR-A3). */
export function ProfileCard({ initial }: { initial: StudentProfile }) {
  const [profile, setProfile] = React.useState(initial);
  const [editing, setEditing] = React.useState(false);
  const [name, setName] = React.useState("");
  const [refused, setRefused] = React.useState(false);
  const [said, setSaid] = React.useState<string | null>(null);
  const [saved, setSaved] = React.useState(false);
  const [saving, setSaving] = React.useState(false);
  const field = React.useRef<HTMLInputElement>(null);
  const open = React.useRef<HTMLButtonElement>(null);
  const wasEditing = React.useRef(false);
  const press = React.useRef(onePress());

  React.useEffect(() => {
    if (editing) field.current?.focus();
    // The field is gone; without this the focus would be at the top of the page.
    else if (wasEditing.current) open.current?.focus();
    wasEditing.current = editing;
  }, [editing]);

  const begin = () => {
    setName(profile.name);
    setRefused(false);
    setSaid(null);
    setSaved(false);
    setEditing(true);
  };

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
        setProfile(next);
        renameInSession(next.name);
        setSaved(true);
        setEditing(false);
      } catch (error) {
        const code = error instanceof ProblemError ? error.problem.code : null;
        if (code === "NAME_LOCKED") {
          setProfile((now) => ({ ...now, name_locked: true }));
          setEditing(false);
        } else if (code === "VALIDATION_FAILED") {
          setRefused(true);
          field.current?.focus();
        } else setSaid(accountMessage(error));
      } finally {
        setSaving(false);
      }
    });
  };

  return (
    <section aria-label={strings.layout.account} data-testid="account-profile">
      <div className="flex items-center gap-3 rounded-lg border border-border bg-card p-3.5">
        <span
          aria-hidden
          className="flex size-[52px] shrink-0 items-center justify-center rounded-full bg-sh-navy-900 font-display dark:bg-background text-[22px] font-bold text-sh-gold-300"
        >
          {[...profile.name.trim()][0]}
        </span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="break-words text-[17px] font-semibold text-heading" data-testid="account-name">
            {profile.name}
          </span>
          <bdi dir="ltr" className="break-all text-end text-[13px] text-muted-foreground">
            {profile.email}
          </bdi>
        </span>
      </div>

      {editing ? (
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
            <Button type="button" variant="ghost" disabled={saving} onClick={() => setEditing(false)}>
              {words.cancel}
            </Button>
          </div>
        </form>
      ) : profile.name_locked ? (
        <p className="mt-2 flex items-center gap-2 px-1 text-xs text-muted-foreground">
          <Lock className="size-3.5 shrink-0" strokeWidth={2} aria-hidden />
          {words.locked}
        </p>
      ) : (
        <div className="mt-1 flex flex-wrap items-center gap-x-2 px-1">
          {profile.name_complete ? null : <p className="text-small text-badge-ongoing-foreground">{words.complete}</p>}
          <button
            ref={open}
            type="button"
            onClick={begin}
            className="flex min-h-11 items-center rounded-sm text-sm font-medium text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {words.edit}
          </button>
        </div>
      )}
      <p role="status" className="px-1 text-small text-badge-completed-foreground empty:hidden">
        {saved && !editing ? words.saved : null}
      </p>
    </section>
  );
}
