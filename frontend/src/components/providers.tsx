"use client";

import * as React from "react";
import { ThemeProvider } from "next-themes";
import { SessionRehydrator } from "@/lib/identity/session-rehydrator";
import { PasswordChangeGuard } from "@/lib/identity/password-change-guard";
import { WorkspaceGuard } from "@/lib/identity/workspace-guard";

/** App-wide client providers: the colour theme and the in-memory session. */
export function Providers({ children }: { children: React.ReactNode }) {
  return (
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <SessionRehydrator />
      {/* Runs after rehydration, so a reload onto a signed-in surface with a
          restricted credential is redirected rather than left to 403. */}
      <PasswordChangeGuard />
      {/* Sends a signed-out visitor on the admin area to sign in. Suspense because it reads the
          query string to carry it across sign-in. */}
      <React.Suspense fallback={null}>
        <WorkspaceGuard />
      </React.Suspense>
      {children}
    </ThemeProvider>
  );
}
