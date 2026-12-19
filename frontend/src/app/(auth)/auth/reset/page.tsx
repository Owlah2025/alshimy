"use client";

import * as React from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { RecoveryRequestForm } from "@/components/auth/recovery-request-form";
import { strings } from "@/lib/strings";

export default function RecoverPage() {
  return (
    <AuthShell title={strings.auth.recover.title} intro={strings.auth.recover.intro}>
      {/* RecoveryRequestForm reads query parameters, so it needs a Suspense
          boundary to stay statically renderable. */}
      <React.Suspense fallback={null}>
        <RecoveryRequestForm />
      </React.Suspense>
    </AuthShell>
  );
}
