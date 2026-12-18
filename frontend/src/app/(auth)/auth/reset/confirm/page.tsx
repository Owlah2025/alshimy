"use client";

import * as React from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { RecoveryResetForm } from "@/components/auth/recovery-reset-form";
import { strings } from "@/lib/strings";

export default function ResetPasswordPage() {
  return (
    <AuthShell title={strings.auth.resetPassword.title} intro={strings.auth.resetPassword.intro}>
      {/* RecoveryResetForm reads query parameters, so it needs a Suspense
          boundary to stay statically renderable. */}
      <React.Suspense fallback={null}>
        <RecoveryResetForm />
      </React.Suspense>
    </AuthShell>
  );
}
