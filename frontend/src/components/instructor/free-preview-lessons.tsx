"use client";

import type { SectionWire } from "@/lib/api/catalog";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { LessonPublicPreviewRow } from "./lesson-public-preview-toggle";

/**
 * Every lesson of the draft with its free-preview switch, on the cover step (V3 screen 06).
 *
 * The same per-lesson decision as the lesson inspector's Access tab, offered where the prototype
 * puts it. Archived lessons are left out: no student who could buy now would ever receive them.
 */
export function FreePreviewLessons({
  courseID,
  revisionID,
  sections,
  locale,
  labels,
  emptyLabel,
  onChanged,
}: {
  courseID: string;
  revisionID: string;
  sections: SectionWire[];
  locale: "ar" | "en";
  labels: Dictionary["instructor"]["curriculum"];
  emptyLabel: string;
  onChanged: () => void | Promise<void>;
}) {
  const title = (item: { title_ar: string; title_en: string }) => (locale === "ar" ? item.title_ar : item.title_en);
  const rows = sections.flatMap((section) =>
    (section.lessons ?? []).filter((lesson) => !lesson.archived).map((lesson) => ({ section, lesson })),
  );

  if (rows.length === 0) {
    return (
      <p className="text-sm text-muted-foreground" data-testid="free-preview-lessons-empty">
        {emptyLabel}
      </p>
    );
  }

  return (
    <ul className="divide-y divide-border" data-testid="free-preview-lessons">
      {rows.map(({ section, lesson }) => (
        <LessonPublicPreviewRow
          key={lesson.id}
          courseID={courseID}
          revisionID={revisionID}
          lessonID={lesson.id}
          lessonTitle={title(lesson)}
          sectionTitle={title(section)}
          allowPublicPreview={Boolean(lesson.allow_public_preview)}
          hasVideo={Boolean(lesson.video_asset_version_id)}
          videoState={lesson.video_asset_state}
          locale={locale}
          labels={labels}
          onChanged={onChanged}
        />
      ))}
    </ul>
  );
}
