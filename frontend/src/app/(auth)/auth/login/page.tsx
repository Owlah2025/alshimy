import type { Metadata } from "next";
import { LoginForm } from "@/components/auth/login-form";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.auth.login.title, robots: { index: false } };

export default function LoginPage() {
  return <LoginForm />;
}
