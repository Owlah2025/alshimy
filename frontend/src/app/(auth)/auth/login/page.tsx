"use client";

import * as React from "react";
import { AuthShell } from "@/components/auth/auth-shell";
import { LoginForm } from "@/components/auth/login-form";
import { strings } from "@/lib/strings";

export default function LoginPage() {
  return (
    <AuthShell title={strings.auth.login.title} intro={strings.auth.login.intro} activeStep={2}>
      {/* LoginForm reads the reason and returnTo query parameters, so it needs
          a Suspense boundary to stay statically renderable. */}
      <React.Suspense fallback={null}>
        <LoginForm />
      </React.Suspense>
    </AuthShell>
  );
}
