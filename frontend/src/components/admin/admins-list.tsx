"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { adminMessage, fieldCode } from "@/lib/admin/messages";
import { settingsApi, type AdminEntry } from "@/lib/api/settings";
import { asciiEmail, validEmail } from "@/lib/identity/validation";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { Notice } from "./notice";
import { describe } from "./panel";
import { SettingsCard } from "./settings-tabs";
import { useAction } from "./use-action";

const copy = strings.settings.admins;

/** المديرين (AdminSettings artboard, BR-A6): who is on the list, the empty places, and adding one. */
export function AdminsList({ initial, limit }: { initial: AdminEntry[]; limit: number }) {
  const id = React.useId();
  const [admins, setAdmins] = React.useState(initial);
  const [email, setEmail] = React.useState("");
  const [typedError, setTypedError] = React.useState<string>();
  const [removing, setRemoving] = React.useState<AdminEntry | null>(null);
  const [done, setDone] = React.useState<string | null>(null);
  const adding = useAction();
  const removal = useAction();

  const refused = fieldCode(adding.error, "email");
  const refusal = refused ? (refused === "ALREADY_LISTED" ? copy.alreadyListed : copy.malformedEmail) : undefined;
  const emailError = typedError ?? refusal;
  const notice = done ? { ok: done } : adding.error && !emailError ? { error: adding.error } : null;

  const add = () => {
    const problem = !asciiEmail(email) ? copy.asciiEmail : !validEmail(email) ? copy.invalidEmail : undefined;
    setTypedError(problem);
    if (problem) {
      setDone(null);
      return;
    }
    void adding.run(async () => {
      setDone(null);
      const added = await settingsApi.addAdmin(email.trim());
      setAdmins((list) => [...list, added]);
      setEmail("");
      setDone(added.needs_new_password ? copy.addedNeedsPassword(added.email) : copy.addedPending(added.email));
    });
  };

  return (
    <>
      <Notice value={notice} className="mb-3.5" />
      <SettingsCard label={copy.title}>
        <div className="flex items-center justify-between gap-2.5">
          <h2 className="font-body text-[17px] font-semibold text-heading">{copy.title}</h2>
          <span className="rounded-pill bg-badge-ongoing px-2.5 py-[3px] text-[13px] font-semibold text-badge-ongoing-foreground" data-testid="admins-count">
            {copy.count(admins.length, limit)}
          </span>
        </div>
        <p className="text-small leading-[1.7] text-nav-muted">{copy.intro}</p>
        <ul className="overflow-hidden rounded-[10px] border border-border" data-testid="admins-list">
          {admins.map((admin) => (
            <li key={admin.email} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-table-line px-3.5 py-2.5 last:border-b-0">
              <span aria-hidden className="flex size-9 shrink-0 items-center justify-center rounded-full bg-sh-navy-50 font-semibold text-sh-navy-700 dark:bg-secondary dark:text-primary">
                {admin.email.charAt(0).toUpperCase()}
              </span>
              <span className="min-w-[140px] flex-1">
                <span className="block break-words text-small font-semibold">
                  {admin.name ?? copy.noName} {admin.self ? copy.you : null}
                </span>
                <span dir="ltr" className="block break-all text-end text-[13px] text-muted-foreground">
                  {admin.email}
                </span>
              </span>
              <span
                className={cn(
                  "shrink-0 rounded-[6px] px-2 py-0.5 text-xs font-semibold",
                  admin.status === "active"
                    ? "bg-badge-completed text-badge-completed-foreground"
                    : "bg-sh-navy-50 text-sh-navy-700 dark:bg-secondary dark:text-primary",
                )}
              >
                {admin.needs_new_password ? copy.status.needsPassword : copy.status[admin.status]}
              </span>
              {admin.self ? null : (
                <Button
                  type="button"
                  variant="secondary"
                  size="sm"
                  className="shrink-0 px-3 text-[13px] text-destructive"
                  aria-label={copy.removeAria(admin.email)}
                  onClick={() => {
                    removal.setError(null);
                    setRemoving(admin);
                  }}
                >
                  {strings.content.remove}
                </Button>
              )}
            </li>
          ))}
          {Array.from({ length: Math.max(0, limit - admins.length) }, (_, index) => (
            <li key={`empty-${index}`} className="border-b border-table-line bg-background px-3.5 py-3 text-[13px] text-muted-foreground last:border-b-0">
              {copy.emptySlot}
            </li>
          ))}
        </ul>
        {admins.length < limit ? (
          <form
            noValidate
            onSubmit={(event) => {
              event.preventDefault();
              add();
            }}
          >
            <Field compact announceError label={copy.add} htmlFor={`${id}-email`} error={emailError}>
              <div className="flex gap-2">
                <Input
                  {...describe(`${id}-email`, emailError)}
                  // Not type="email", for the reason in the sign-up form.
                  type="text"
                  inputMode="email"
                  autoCapitalize="none"
                  autoCorrect="off"
                  spellCheck={false}
                  dir="ltr"
                  controlSize="sm"
                  autoComplete="off"
                  placeholder="name@example.com"
                  className="text-end"
                  value={email}
                  onChange={(event) => setEmail(event.target.value)}
                />
                <Button type="submit" variant="secondary" size="sm" className="shrink-0" disabled={adding.busy}>
                  {copy.addButton}
                </Button>
              </div>
            </Field>
          </form>
        ) : (
          <p className="text-[13px] text-badge-ongoing-foreground">{copy.full}</p>
        )}
        <p className="text-xs text-muted-foreground">{copy.rules}</p>
      </SettingsCard>
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={copy.removeTitle(removing?.email ?? "")}
        body={removing?.status === "pending" ? copy.removePendingBody : copy.removeBody}
        confirmLabel={strings.content.remove}
        cancelLabel={strings.content.cancel}
        busy={removal.busy}
        error={removal.error ? adminMessage(removal.error) : null}
        onConfirm={() =>
          void removal.run(async () => {
            if (!removing) return;
            await settingsApi.removeAdmin(removing.email);
            setAdmins((list) => list.filter((admin) => admin.email !== removing.email));
            adding.setError(null);
            setDone(copy.removed(removing.email));
            setRemoving(null);
          })
        }
      />
    </>
  );
}
