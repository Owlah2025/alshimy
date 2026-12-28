import type { Metadata } from "next";
import { ResetForm } from "@/components/auth/reset-form";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.auth.recover.title, robots: { index: false } };

export default function ResetPage() {
  return <ResetForm />;
}
