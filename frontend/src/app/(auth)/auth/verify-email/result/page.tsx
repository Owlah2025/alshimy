"use client";

import * as React from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { VerificationConsumer } from "@/components/auth/verification-consumer";
import { strings } from "@/lib/strings";

export default function VerificationResultPage() {
  return (
    <AuthShell title={strings.auth.result.title} intro={strings.auth.result.intro} activeStep={1}>
      {/* VerificationConsumer reads query parameters, so it needs a Suspense
          boundary to stay statically renderable. */}
      <React.Suspense fallback={null}>
        <VerificationConsumer />
      </React.Suspense>
    </AuthShell>
  );
}
