"use client";

import Link from "next/link";
import { Check } from "lucide-react";
import type { PublicCourse } from "@/lib/api/public-catalog";
import { useLocale } from "@/lib/i18n/locale-provider";
import { CourseCover } from "@/components/v3/course-cover";
import { V3Badge } from "@/components/v3/v3-badge";
import { DisplayHeading } from "@/components/ui/typography";
import { catalogueCopy } from "./catalogue-copy";
import { PriceDisplay } from "./price-display";
import { ThumbnailImage } from "./thumbnail-image";
import { useStorefront } from "./storefront-frame";

/** The store's page heading: the workspace's in the Student's workspace, the public one otherwise. */
export function StoreHeading({ title, lead }: { title: string; lead: string }) {
  const { workspace } = useStorefront();
  if (!workspace) return <DisplayHeading as="h1">{title}</DisplayHeading>;
  return (
    <header className="mb-1">
      <h1 className="text-balance font-display text-[1.6rem] font-bold leading-tight text-foreground">{title}</h1>
      <p className="mt-1 max-w-[70ch] text-[15px] leading-relaxed text-muted-foreground">{lead}</p>
    </header>
  );
}

/**
 * A Course in the store, as the V3 prototype draws it (screen 23): its cover — the uploaded image
 * or the generated Gradex cover — then the title, university and code, instructor and price, and
 * for a signed-in Student what they already own of it.
 */
export function StoreCourseCard({ course }: { course: PublicCourse }) {
  const { locale } = useLocale();
  const t = catalogueCopy[locale];
  const { ownership } = useStorefront();
  const owned = ownership.get(course.id);
  const code = course.subject?.code ?? null;

  return (
    <Link
      href={`/${locale}/catalog/${course.slug}`}
      data-testid={`store-course-${course.id}`}
      className="flex h-full flex-col overflow-hidden rounded-lg border border-border bg-card text-foreground shadow-sm transition-shadow hover:shadow-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
    >
      <div className="px-3 pt-3">
        {course.thumbnail?.card_url ? (
          <ThumbnailImage src={course.thumbnail.card_url} className="aspect-video w-full rounded-md object-cover" />
        ) : (
          <CourseCover courseID={course.id} title={course.title} code={code} />
        )}
      </div>
      <div className="flex flex-1 flex-col gap-1.5 px-4 pb-4 pt-3.5">
        <h2 className="font-display text-[1.02rem] font-bold leading-tight">
          <bdi>{course.title}</bdi>
        </h2>
        {course.university ? (
          <p className="text-[0.85rem] text-muted-foreground">
            <bdi>{course.university.label}</bdi>
          </p>
        ) : null}
        {/* Where the Course sits in the study plan: major, subject (with its code) and year, as the
            catalogue has always shown them. A Latin code keeps its own order inside Arabic. */}
        {course.major || course.subject || course.study_year ? (
          <ul className="flex flex-wrap gap-1.5" data-testid={`store-course-academic-${course.id}`}>
            {[course.major, course.subject, course.study_year]
              .filter((term): term is NonNullable<typeof term> => Boolean(term))
              .map((term) => (
                <li
                  key={term.label}
                  className="rounded-full bg-muted px-2 py-0.5 text-[0.75rem] font-semibold text-gx-ink-700 dark:text-muted-foreground"
                >
                  <bdi>{term.label}</bdi>
                  {term.code ? (
                    <>
                      {" · "}
                      <span dir="ltr" className="font-mono [unicode-bidi:isolate]">
                        {term.code}
                      </span>
                    </>
                  ) : null}
                </li>
              ))}
          </ul>
        ) : null}
        <p className="text-[0.85rem] text-muted-foreground">
          {t.instructor}: <bdi>{course.instructor_display_name}</bdi>
        </p>
        {course.has_preview ? <p className="text-[0.85rem] text-primary">{t.preview}</p> : null}
        <div className="mt-auto flex flex-wrap items-end justify-between gap-2 pt-2">
          {course.price ? (
            <span className="flex items-baseline gap-1.5">
              <PriceDisplay price={course.price} locale={locale} compact />
              <span className="text-[0.78rem] text-muted-foreground">{t.fullCoursePrice}</span>
            </span>
          ) : (
            <span />
          )}
          {owned ? (
            <V3Badge tone="live" icon={Check} data-testid={`store-course-owned-${course.id}`}>
              {owned.label}
            </V3Badge>
          ) : null}
        </div>
      </div>
    </Link>
  );
}
