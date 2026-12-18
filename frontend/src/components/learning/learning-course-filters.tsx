"use client";

import * as React from "react";
import { cn } from "@/lib/utils";
import {
  initialLearningCourseFilter,
  matchesLearningCourseFilter,
  type LearningCourseFilter,
  type LearningCourseFilterCard,
} from "./learning-course-filter-model";

export type LearningCourseFilterLabels = {
  filterLabel: string;
  inProgress: string;
  completed: string;
  all: string;
  empty: string;
};

export function LearningCourseFilters({
  cards,
  labels,
}: {
  cards: Array<LearningCourseFilterCard & { key: string; content: React.ReactNode }>;
  labels: LearningCourseFilterLabels;
}) {
  const [filter, setFilter] = React.useState<LearningCourseFilter>(() =>
    initialLearningCourseFilter(cards),
  );
  const filters: Array<{ value: LearningCourseFilter; label: string }> = [
    { value: "in-progress", label: labels.inProgress },
    { value: "completed", label: labels.completed },
    { value: "all", label: labels.all },
  ];
  const visible = cards.filter((card) => matchesLearningCourseFilter(card, filter));

  return (
    <div>
      {/* The same status chips as the Instructor's My courses (V3 prototype). */}
      <div className="flex max-w-full flex-wrap gap-1.5" role="group" aria-label={labels.filterLabel}>
        {filters.map((filterOption) => (
          <button
            key={filterOption.value}
            type="button"
            aria-pressed={filter === filterOption.value}
            onClick={() => setFilter(filterOption.value)}
            className={cn(
              "min-h-11 sm:min-h-9 rounded-full border px-3.5 text-[0.85rem] font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
              filter === filterOption.value
                ? "border-gx-navy bg-gx-navy text-white dark:border-primary dark:bg-primary"
                : "border-border bg-card text-gx-ink-700 hover:bg-muted dark:text-muted-foreground",
            )}
          >
            {filterOption.label}
          </button>
        ))}
      </div>
      {visible.length === 0 ? (
        <p className="mt-6 rounded-lg border border-dashed border-border px-4 py-8 text-center text-sm text-muted-foreground">
          {labels.empty}
        </p>
      ) : (
        <ul className="mt-4 grid gap-4 [grid-template-columns:repeat(auto-fill,minmax(260px,1fr))] max-[480px]:grid-cols-1">
          {visible.map((card) => (
            <li key={card.key}>{card.content}</li>
          ))}
        </ul>
      )}
    </div>
  );
}
