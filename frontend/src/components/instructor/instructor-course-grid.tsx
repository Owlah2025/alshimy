"use client";

import * as React from "react";
import Link from "next/link";
import { Search, SearchX } from "lucide-react";
import type { CourseWire } from "@/lib/api/authoring";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { useLocale } from "@/lib/i18n/locale-provider";
import { formatFils } from "@/lib/formatters/currency";
import { EmptyState } from "@/components/common/empty-state";
import { LoadingState, SkeletonBlock } from "@/components/common/loading-state";
import { Button } from "@/components/ui/button";
import { CourseCover } from "@/components/v3/course-cover";
import { V3Badge, type V3BadgeTone } from "@/components/v3/v3-badge";
import { cn } from "@/lib/utils";
import { academicIdentity, academicIdentitySummary } from "./academic-identity";
import { courseDisplayTitle, courseStanding, type InstructorCourseStage } from "./course-standing";

type CoursesLabels = Dictionary["instructor"]["courses"];
type V3Labels = Dictionary["instructor"]["v3"];
type StandingLabels = Dictionary["instructor"]["standing"];

type Filter = "all" | "live" | "changes" | "draft";

/** The prototype's three course states, read from the server's standing for the Course. */
export function courseFilterOf(stage: InstructorCourseStage): Exclude<Filter, "all"> {
  if (stage === "PUBLISHED") return "live";
  if (stage === "DRAFT_UPDATE") return "changes";
  return "draft";
}

export function courseBadge(stage: InstructorCourseStage, labels: V3Labels): { tone: V3BadgeTone; label: string } {
  switch (stage) {
    case "PUBLISHED":
      return { tone: "live", label: labels.statusLive };
    case "DRAFT_UPDATE":
      return { tone: "changes", label: labels.statusChanges };
    case "IN_REVIEW":
      return { tone: "info", label: labels.statusInReview };
    case "CHANGES_REQUESTED":
      // Returned with a reason: the Instructor's turn, and never the same word as a plain draft.
      return { tone: "accent", label: labels.statusReturned };
    default:
      return { tone: "draft", label: labels.statusDraft };
  }
}

/**
 * My courses, as the V3 prototype draws it (D-119 item 13): search, status chips, and a card per
 * Course with its generated cover. A card is a link to that Course's builder — choosing a Course
 * happens once, and everything after that happens inside the builder.
 */
export function InstructorCourseGrid({
  courses,
  loading,
  onCreate,
  labels,
  v3,
  standingLabels,
}: {
  courses: CourseWire[];
  loading: boolean;
  onCreate: () => void;
  labels: CoursesLabels;
  v3: V3Labels;
  standingLabels: StandingLabels;
}) {
  const { locale } = useLocale();
  const [query, setQuery] = React.useState("");
  const [filter, setFilter] = React.useState<Filter>("all");

  if (loading) {
    return (
      <div data-testid="owned-course-list">
        <LoadingState label={labels.loading} visuallyHidden />
        <SkeletonBlock rows={3} />
      </div>
    );
  }

  if (courses.length === 0) {
    return (
      <div data-testid="owned-course-list" className="rounded-lg border border-border bg-card shadow-sm">
        <EmptyState
          density="compact"
          title={labels.emptyTitle}
          description={labels.emptyBody}
          action={
            <Button type="button" size="sm" onClick={onCreate} data-testid="empty-create-course">
              {labels.emptyAction}
            </Button>
          }
        />
      </div>
    );
  }

  const needle = query.trim().toLowerCase();
  const shown = courses.filter((course) => {
    const standing = courseStanding(course);
    if (filter !== "all" && courseFilterOf(standing.stage) !== filter) return false;
    if (!needle) return true;
    const code = course.academic_context?.subject?.official_code ?? "";
    const revision = course.editable_revision ?? course.live_revision;
    return `${revision?.title_ar ?? ""} ${revision?.title_en ?? ""} ${code}`.toLowerCase().includes(needle);
  });

  const chips: Array<[Filter, string]> = [
    ["all", v3.filterAll],
    ["live", v3.filterLive],
    ["changes", v3.filterChanges],
    ["draft", v3.filterDraft],
  ];

  return (
    <div>
      <div className="mb-4 flex flex-wrap items-center gap-3">
        <div className="relative min-w-0 max-w-[420px] flex-1">
          <Search className="pointer-events-none absolute start-3 top-1/2 size-[18px] -translate-y-1/2 text-muted-foreground" aria-hidden />
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={v3.searchPlaceholder}
            aria-label={v3.searchLabel}
            data-testid="owned-course-search"
            className="min-h-[42px] w-full rounded-md border border-gx-ink-300 bg-card py-2 pe-3 ps-[38px] text-[15px] focus:border-ring focus:outline-none focus:ring-[3px] focus:ring-ring/35"
          />
        </div>
        <div role="group" aria-label={v3.filterLabel} className="flex flex-wrap gap-1.5">
          {chips.map(([value, label]) => (
            <button
              key={value}
              type="button"
              aria-pressed={filter === value}
              onClick={() => setFilter(value)}
              data-testid={`owned-course-filter-${value}`}
              className={cn(
                "rounded-full border px-3 py-1 text-[0.8rem] font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                filter === value
                  ? "border-gx-navy bg-gx-navy text-white"
                  : "border-border bg-card text-gx-ink-700 hover:bg-muted dark:text-muted-foreground",
              )}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      {shown.length === 0 ? (
        <div data-testid="owned-course-list" className="rounded-lg border border-border bg-card shadow-sm">
          <EmptyState density="compact" icon={<SearchX className="size-9 text-gx-ink-400" aria-hidden />} title={v3.noMatchTitle} description={v3.noMatchBody} />
        </div>
      ) : (
        <ul
          data-testid="owned-course-list"
          className="grid gap-4 [grid-template-columns:repeat(auto-fill,minmax(260px,1fr))] max-[480px]:grid-cols-1"
        >
          {shown.map((course) => {
            const standing = courseStanding(course);
            const badge = courseBadge(standing.stage, v3);
            const title = courseDisplayTitle(course, locale, labels.untitled);
            const academic = academicIdentitySummary(academicIdentity(course, locale));
            const revision = course.editable_revision ?? course.live_revision;
            const sections = revision?.sections ?? [];
            const lessons = sections.reduce((total, section) => total + (section.lessons?.length ?? 0), 0);
            const live = Boolean(course.live_revision_id);
            const liveNumber = course.live_revision?.revision_number;
            const institution =
              locale === "ar" ? course.academic_context?.institution_name_ar : course.academic_context?.institution_name_en;
            return (
              <li key={course.id}>
                <Link
                  // No step in the address: the builder opens on the first step that still needs the
                  // Instructor, which is the contract a card must not override.
                  href={`/${locale}/instructor/courses/${encodeURIComponent(course.id)}`}
                  data-testid={`owned-course-${course.id}`}
                  data-course-stage={standing.stage}
                  data-revision-state={standing.wire}
                  className="block h-full overflow-hidden rounded-lg border border-border bg-card text-foreground shadow-sm transition-shadow hover:shadow-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
                >
                  <div className="px-3 pt-3">
                    <CourseCover courseID={course.id} title={title} code={course.academic_context?.subject?.official_code} />
                  </div>
                  <div className="flex flex-col gap-1.5 px-4 pb-4 pt-3.5">
                    <div className="flex items-center justify-between gap-2">
                      <V3Badge tone={badge.tone} data-testid={`owned-course-standing-${course.id}`}>
                        {badge.label}
                      </V3Badge>
                      <span className="text-[0.78rem] text-muted-foreground">
                        {live && liveNumber ? v3.revision.replace("{n}", String(liveNumber)) : live ? v3.statusLive : v3.notPublished}
                      </span>
                    </div>
                    <h3 className="font-display text-[1.02rem] font-bold leading-tight">
                      <bdi>{title}</bdi>
                    </h3>
                    <p className="text-[0.85rem] text-muted-foreground" data-testid={`owned-course-academic-${course.id}`}>
                      <bdi>{academic || institution || labels.academicUnset}</bdi>
                    </p>
                    <p className="flex flex-wrap items-center gap-2 text-[0.85rem] text-muted-foreground">
                      <span>
                        {sections.length} {v3.sections}
                      </span>
                      <span aria-hidden>·</span>
                      <span>
                        {lessons} {v3.lessons}
                      </span>
                      {typeof course.price_minor_units === "number" ? (
                        <>
                          <span aria-hidden>·</span>
                          <span dir="ltr" className="font-mono font-semibold text-foreground [unicode-bidi:isolate]">
                            {formatFils(course.price_minor_units, locale)}
                          </span>
                        </>
                      ) : null}
                    </p>
                    <span className="sr-only" data-testid={`owned-course-actor-${course.id}`}>
                      {standingLabels.actor[standing.actor]}
                    </span>
                  </div>
                </Link>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
