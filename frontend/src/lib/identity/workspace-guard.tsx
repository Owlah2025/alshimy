"use client";

import * as React from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useSessionResolution, useSessionView } from "./use-session";
import { signOutInProgressAt, workspaceRedirect } from "./surface-access";

/**
 * Moves a signed-out visitor off the admin area to sign-in. See `workspaceRedirect` for the rules.
 *
 * A usability control, not the authorization boundary: the server refuses those requests whether or
 * not this runs. A principal who still owes a password change is left to `PasswordChangeGuard`,
 * which sends them to the one screen they can act on.
 */
export function WorkspaceGuard() {
  const resolution = useSessionResolution();
  const session = useSessionView();
  const pathname = usePathname();
  const searchParams = useSearchParams();
  const router = useRouter();

  const query = searchParams?.toString() ?? "";
  React.useEffect(() => {
    if (!pathname || session?.password_change_required) return;
    const destination = workspaceRedirect({
      path: query ? `${pathname}?${query}` : pathname,
      resolution,
      signingOutFrom: signOutInProgressAt(pathname),
    });
    // replace, not push: the page being left only produces refusals, so it must not sit in
    // history for the back button to return to.
    if (destination) router.replace(destination);
  }, [resolution, session?.password_change_required, pathname, query, router]);

  return null;
}
