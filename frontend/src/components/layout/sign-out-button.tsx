"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import { Button, type ButtonProps } from "@/components/ui/button";
import { strings } from "@/lib/strings";
import { deleteSession } from "@/lib/api/identity";
import { leaveAccount } from "@/lib/identity/account-mark";
import { clearSession, currentCSRFToken } from "@/lib/identity/session";
import { noteSignOutFrom, signInPath } from "@/lib/identity/surface-access";
import { cn } from "@/lib/utils";

/**
 * Ending the session, in one place.
 *
 * The menu, the account page and the admin area all need it and must behave identically — a
 * sign-out that clears local state on one surface and not the other is the kind of difference
 * nobody notices until a shared machine is involved. Extracted rather than duplicated for that
 * reason; a surface that draws its own control signs out through `useSignOut`.
 */
export function SignOutButton({
  size = "sm",
  variant = "secondary",
  className,
}: {
  size?: ButtonProps["size"];
  variant?: ButtonProps["variant"];
  className?: string;
}) {
  const { signOut, signingOut } = useSignOut();

  return (
    <Button
      variant={variant}
      size={size}
      onClick={signOut}
      disabled={signingOut}
      className={cn(className)}
    >
      {signingOut ? strings.auth.session.signingOut : strings.auth.session.signOut}
    </Button>
  );
}

/** `to`: where the browser goes then, for whoever has to sign in again to go on. */
export function useSignOut(to = `${signInPath}?reason=signed-out`): { signOut: () => Promise<void>; signingOut: boolean } {
  const router = useRouter();
  const [signingOut, setSigningOut] = React.useState(false);

  async function signOut() {
    setSigningOut(true);
    try {
      // The small player closes and the last places go to the account, while it is still open (spec 007, FR-015).
      await leaveAccount();
      const csrf = currentCSRFToken();
      // No token means this document never held a session, or already dropped
      // it. Returning early made the control do nothing at all — no local
      // clear, no navigation, no feedback — which is the one outcome a reader
      // pressing Sign out cannot distinguish from being ignored. The local
      // teardown below is exactly what they asked for and runs either way; only
      // the server call, which cannot be made without the token, is skipped.
      if (csrf) await deleteSession(csrf);
    } catch {
      // Logout is best-effort from the browser's side. The server is authoritative, and a failed
      // call must still drop local state rather than leave a signed-out-looking header holding a
      // live CSRF token.
    } finally {
      // Before the clear: the workspace guard must not turn this navigation into a sign-in prompt
      // that returns the next person to this workspace.
      noteSignOutFrom(window.location.pathname);
      clearSession();
      setSigningOut(false);
      router.push(to);
    }
  }

  return { signOut, signingOut };
}
