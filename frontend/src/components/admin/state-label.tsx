import * as React from "react";
import { Badge } from "@/components/ui/badge";
import type { PublishState } from "@/lib/api/content";
import { strings } from "@/lib/strings";

/** «محتاج مراجعة» beside a title: a video changed on YouTube, and an admin has to look (spec 004, D4). */
export function WithReview({
  needed,
  count,
  onTint = false,
  children,
}: {
  needed: boolean;
  /** How many lessons, when a series stands for them. */
  count?: number;
  /** On the row of the open lesson, which has the colour of the label. */
  onTint?: boolean;
  children: React.ReactNode;
}) {
  if (!needed) return children;
  return (
    <span className="flex flex-wrap items-center gap-x-2 gap-y-2">
      {children}
      <Badge size="sm" variant="pending" className={onTint ? "bg-card" : undefined} data-testid="needs-review">
        {count ? strings.content.needsReviewCount(count) : strings.content.needsReview}
      </Badge>
    </span>
  );
}

/** منشور in green, مسودة and مخفي in grey, as the النشر column of the AdminContent artboard. */
export function StateLabel({ state }: { state: PublishState }) {
  return (
    <span className={state === "published" ? "text-badge-completed-foreground" : "text-muted-foreground"}>
      {strings.content.states[state]}
    </span>
  );
}
