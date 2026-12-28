"use client";

import * as React from "react";
import Link from "next/link";
import { useSignOut } from "@/components/layout/sign-out-button";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { accountMessage } from "@/lib/identity/email-code";
import { passwordChangePath, withReturnTo } from "@/lib/identity/return-to";
import { strings } from "@/lib/strings";
import { DeleteAccount } from "./delete-account";
import { useEndAllSessions } from "./use-end-all-sessions";

const words = strings.account;
const asked = strings.settings.sessions;

/** «اخرج من كل الأجهزة», under the list of them. */
export function EndAllSessions() {
  const [asking, setAsking] = React.useState(false);
  const { endAll, busy, error, setError } = useEndAllSessions();
  return (
    <>
      <Button
        type="button"
        variant="secondary"
        size="sm"
        className="mt-2.5 text-destructive"
        onClick={() => {
          setError(null);
          setAsking(true);
        }}
      >
        {words.devices.endAll}
      </Button>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={asked.endAllTitle}
        body={asked.endAllBody}
        confirmLabel={words.devices.endAll}
        cancelLabel={words.cancel}
        busy={busy}
        error={error ? accountMessage(error) : null}
        onConfirm={() => void endAll()}
      />
    </>
  );
}

/** The end of the page: a new password, and signing out on this device (Account artboard, D10), and the end of the account. */
export function AccountExits({ running }: { running: boolean }) {
  const { signOut, signingOut } = useSignOut();
  const row = "flex h-11 w-full items-center justify-center rounded-md text-[15px] font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";
  return (
    <div className="mt-6 flex flex-col">
      <Link href={withReturnTo(passwordChangePath, "/me")} className={`${row} text-primary`}>
        {words.password}
      </Link>
      <button type="button" onClick={() => void signOut()} disabled={signingOut} className={`${row} text-destructive disabled:opacity-60`}>
        {signingOut ? strings.auth.session.signingOut : strings.auth.session.signOut}
      </button>
      <DeleteAccount running={running} className={`${row} text-muted-foreground`} />
    </div>
  );
}
