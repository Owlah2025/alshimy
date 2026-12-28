import type { Metadata } from "next";
import { PasswordChangeForm } from "@/components/auth/password-change-form";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.auth.passwordChange.title, robots: { index: false } };

export default function PasswordChangePage() {
  return <PasswordChangeForm />;
}
