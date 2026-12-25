"use client";

import * as React from "react";
import { SessionList, type OwnSessionRow } from "@/components/account/session-list";
import { useEndAllSessions } from "@/components/account/use-end-all-sessions";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { strings } from "@/lib/strings";
import { useSendingFilms } from "@/lib/upload/upload-provider";
import { SettingsCard } from "./settings-tabs";

const copy = strings.settings.sessions;

/** Where the admin's own account is open, and ending all of it (spec 009, D9). */
export function OwnSessions({ sessions }: { sessions: OwnSessionRow[] }) {
  const [asking, setAsking] = React.useState(false);
  const ending = useEndAllSessions();
  const sending = useSendingFilms();

  return (
    <>
      <SettingsCard label={copy.title}>
        <h2 className="font-body text-[17px] font-semibold text-heading">{copy.title}</h2>
        <p className="text-small leading-[1.7] text-nav-muted">{copy.intro}</p>
        <SessionList sessions={sessions} />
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
        onConfirm={() => void ending.endAll()}
      />
    </>
  );
}
