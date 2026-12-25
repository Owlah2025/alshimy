"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { deleteAllSessions, sessionCSRFToken } from "@/lib/api/identity";
import { clearSession } from "@/lib/identity/session";
import { noteSignOutFrom, signInPath } from "@/lib/identity/surface-access";
import { strings } from "@/lib/strings";
import { useSendingFilms } from "@/lib/upload/upload-provider";
import { SettingsCard } from "./settings-tabs";
import { useAction } from "./use-action";

const copy = strings.settings.sessions;

/** The times come written, so the server and the browser print the same text. */
export type OwnSessionRow = { id: string; current: boolean; signedIn: string; lastUsed: string };

/** Where the admin's own account is open, and ending all of it (spec 009, D9). */
export function OwnSessions({ sessions }: { sessions: OwnSessionRow[] }) {
  const router = useRouter();
  const [asking, setAsking] = React.useState(false);
  const ending = useAction();
  const sending = useSendingFilms();

  return (
    <>
      <SettingsCard label={copy.title}>
        <h2 className="font-body text-[17px] font-semibold text-heading">{copy.title}</h2>
        <p className="text-small leading-[1.7] text-nav-muted">{copy.intro}</p>
        <ul className="overflow-hidden rounded-[10px] border border-border" data-testid="own-sessions">
          {sessions.map((session) => (
            <li key={session.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-b border-table-line px-3.5 py-2.5 last:border-b-0">
              <span className="min-w-[140px] flex-1">
                <span className="block text-small font-semibold">{copy.signedIn(session.signedIn)}</span>
                <span className="block text-[13px] text-muted-foreground">{copy.lastUsed(session.lastUsed)}</span>
              </span>
              {session.current ? (
                <span className="shrink-0 rounded-[6px] bg-badge-completed px-2 py-0.5 text-xs font-semibold text-badge-completed-foreground">
                  {copy.current}
                </span>
              ) : null}
            </li>
          ))}
        </ul>
        <Button
          type="button"
          variant="secondary"
          size="sm"
          className="self-start text-destructive"
          onClick={() => {
            ending.setError(null);
            setAsking(true);
          }}
        >
          {copy.endAll}
        </Button>
      </SettingsCard>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={copy.endAllTitle}
        body={sending ? `${copy.endAllBody} ${copy.endAllUploading}` : copy.endAllBody}
        confirmLabel={copy.endAll}
        cancelLabel={strings.content.cancel}
        busy={ending.busy}
        error={ending.error ? adminMessage(ending.error) : null}
        onConfirm={() =>
          void ending.run(async () => {
            // Unlike an ordinary sign-out, a failure is said: the other devices would still be open.
            await deleteAllSessions(await sessionCSRFToken());
            noteSignOutFrom(window.location.pathname);
            clearSession();
            router.push(`${signInPath}?reason=signed-out`);
          })
        }
      />
    </>
  );
}
