"use client";

import * as React from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { RegistrationForm } from "@/components/auth/registration-form";
import { strings } from "@/lib/strings";

export default function RegisterPage() {
  return (
    <AuthShell title={strings.auth.register.title} intro={strings.auth.register.intro} activeStep={0}>
      {/* RegistrationForm reads query parameters, so it needs a Suspense
          boundary to stay statically renderable. */}
      <React.Suspense fallback={null}>
        <RegistrationForm />
      </React.Suspense>
    </AuthShell>
  );
}
