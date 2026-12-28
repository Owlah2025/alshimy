"use client";

import { useRouter } from "next/navigation";
import { useAction } from "@/components/admin/use-action";
import { deleteAllSessions, sessionCSRFToken } from "@/lib/api/identity";
import { leaveAccount } from "@/lib/identity/account-mark";
import { clearSession } from "@/lib/identity/session";
import { noteSignOutFrom, signInPath } from "@/lib/identity/surface-access";

/** Ends every session of the own account, this one too. */
export function useEndAllSessions() {
  const router = useRouter();
  const { busy, error, setError, run } = useAction();
  const endAll = () =>
    run(async () => {
      await leaveAccount();
      // Unlike an ordinary sign-out, a failure is said: the other devices would still be open.
      await deleteAllSessions(await sessionCSRFToken());
      noteSignOutFrom(window.location.pathname);
      clearSession();
      router.push(`${signInPath}?reason=signed-out`);
    });
  return { endAll, busy, error, setError };
}
