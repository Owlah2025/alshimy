import { Fragment } from "react";
import Link from "next/link";
import { strings } from "@/lib/strings";

/** The way to a lesson from 1024px (LessonDesktop artboard); the phone has the back header instead. */
export function Breadcrumb({ steps, current }: { steps: { name: string; path: string }[]; current: string }) {
  return (
    <nav aria-label={strings.public.lesson.breadcrumb} className="mb-4 hidden flex-wrap gap-2 text-sm text-muted-foreground lg:flex">
      {steps.map((step) => (
        <Fragment key={step.path}>
          <Link
            href={step.path}
            className="rounded-sm text-primary hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          >
            {step.name}
          </Link>
          <span aria-hidden>‹</span>
        </Fragment>
      ))}
      <span aria-current="page" className="text-foreground">
        {current}
      </span>
    </nav>
  );
}
