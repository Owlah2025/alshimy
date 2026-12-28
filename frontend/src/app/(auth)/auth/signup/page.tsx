import type { Metadata } from "next";
import { SignupForm } from "@/components/auth/signup-form";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.auth.signup.title, robots: { index: false } };

export default function SignupPage() {
  return <SignupForm />;
}
