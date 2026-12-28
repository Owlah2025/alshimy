"use client";

import Link from "next/link";
import { Button } from "@/components/ui/button";
import type { PublicExam } from "@/lib/api/public-types";
import { useAccountHref } from "@/lib/identity/use-account-href";
import { withReturnTo } from "@/lib/identity/return-to";
import { signInPath } from "@/lib/identity/surface-access";
import { examHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { ExamStart } from "./exam-start";

const words = strings.exams;

/** The way into an exam under its rules. The page itself is the same for everybody; who reads it is asked here. */
export function ExamEntry({ exam }: { exam: PublicExam }) {
  const visitor = useAccountHref("/me") === signInPath;
  // A student can have an attempt that runs in an exam that nobody can begin now.
  if (!visitor) return <ExamStart exam={exam} />;
  if (!exam.open) return <p className="mt-4 text-center text-base font-medium text-heading">{words.waits}</p>;
  const here = examHref(exam.series.slug);
  return (
    <section aria-label={words.signIn.title} data-testid="exam-sign-in" className="mt-4">
      <h2 className="text-center font-body text-base font-semibold text-heading">{words.signIn.title}</h2>
      <div className="mt-3 grid grid-cols-2 gap-2.5">
        <Button asChild>
          <Link href={withReturnTo("/auth/signup", here)}>{words.signIn.signUp}</Link>
        </Button>
        <Button asChild variant="secondary" className="border-input bg-card">
          <Link href={withReturnTo(signInPath, here)}>{words.signIn.logIn}</Link>
        </Button>
      </div>
    </section>
  );
}
