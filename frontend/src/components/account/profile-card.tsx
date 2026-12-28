"use client";

import * as React from "react";
import { Lock } from "lucide-react";
import type { StudentProfile } from "@/lib/api/identity";
import { strings } from "@/lib/strings";
import { NameForm } from "./name-form";

const words = strings.account;

/** The letter, the name and the address of a student, and correcting the name while it is open (Account artboard, D9; BR-A3). */
export function ProfileCard({ initial }: { initial: StudentProfile }) {
  const [profile, setProfile] = React.useState(initial);
  const [editing, setEditing] = React.useState(false);
  const [saved, setSaved] = React.useState(false);
  const open = React.useRef<HTMLButtonElement>(null);
  const wasEditing = React.useRef(false);

  React.useEffect(() => {
    // The field is gone; without this the focus would be at the top of the page.
    if (!editing && wasEditing.current) open.current?.focus();
    wasEditing.current = editing;
  }, [editing]);

  const begin = () => {
    setSaved(false);
    setEditing(true);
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
        <NameForm
          initial={profile.name}
          onSaved={(next) => {
            setProfile(next);
            setSaved(true);
            setEditing(false);
          }}
          onLocked={() => {
            setProfile((now) => ({ ...now, name_locked: true }));
            setEditing(false);
          }}
          onCancel={() => setEditing(false)}
        />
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
