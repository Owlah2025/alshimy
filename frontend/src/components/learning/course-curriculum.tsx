"use client";

import * as React from "react";
import Link from "next/link";
import { Check, CheckCircle2, ChevronRight, Circle, CirclePlay, Clock, Lock, Play } from "lucide-react";
import {
  Accordion,
  AccordionContent,
  AccordionItem,
  AccordionTrigger,
} from "@/components/ui/accordion";
import { cn } from "@/lib/utils";
import {
  initiallyOpenSections,
  type CurriculumLesson,
  type CurriculumSection,
} from "./curriculum-model";
import { formatLearningInteger } from "@/lib/formatters/learning";
import type { CurriculumLabels } from "./learning-label-sets";

const stateIcon = {
  completed: CheckCircle2,
  "in-progress": CirclePlay,
  "not-started": Circle,
} as const;

/**
 * The Course's contents, on both the Course page and beside a Lesson.
 *
 * # ONE COMPONENT, TWO PLACES
 *
 * A Student who learns the shape of the outline on the Course page should meet the same shape while
 * they are inside a Lesson. Two components would have drifted immediately: they already disagreed
 * about whether a Lesson row says anything at all about its own state.
 *
 * # WHY DISCLOSURE
 *
 * A Course of three Lessons wants no disclosure and gets none — `initiallyOpenSections` opens every
 * section up to the point where an unbroken column stops being scannable. Past it, the section the
 * Student is actually in opens and the rest stay shut, which is the only arrangement that keeps a
 * forty-Lesson Course usable on a phone. The disclosure itself is the shared Radix accordion, so
 * `aria-expanded`, `aria-controls` and keyboard behaviour are the primitive's rather than
 * reimplemented here.
 *
 * # STATE IS NEVER COLOUR ALONE
 *
 * Each row carries an icon *and* a word: the icon is `aria-hidden` and the state is written out for
 * a screen reader, so "completed" survives both a monochrome rendering and no rendering at all. The
 * Lesson being read is marked with `aria-current="location"` and says "You are here" in words.
 *
 * `location` rather than `page`: the Lesson screen carries a breadcrumb whose last item is the page
 * itself, and that is the canonical `aria-current="page"`. Two elements both announcing "current
 * page" is a worse answer than one saying which page and one saying where in the outline that page
 * sits, which is exactly what these two are.
 */
export function CourseCurriculum({
  courseID,
  locale,
  sections,
  currentLessonID,
  labels,
  headingLevel = "h2",
  materialsByLesson,
  resourcesByLesson,
  variant = "list",
  className,
}: {
  courseID: string;
  locale: "ar" | "en";
  sections: CurriculumSection[];
  currentLessonID?: string | null;
  labels: CurriculumLabels;
  headingLevel?: "h2" | "h3";
  /**
   * Per-Lesson material controls, rendered by the server and handed in already built.
   *
   * The downloads are the server's to compose — it holds the authorization paths and decides
   * whether access even permits them — so this component never receives a material, a file name or
   * a path, only the finished subtree to place.
   */
  materialsByLesson?: Record<string, React.ReactNode>;
  /**
   * Per-Lesson resource controls, placed *on* the Lesson's own row rather than under it.
   *
   * Same rule as `materialsByLesson`: the server composes the subtree, so no download path reaches
   * this component. The two are alternatives, not a pair — a surface with the width for an open
   * list passes the first, a narrow column passes the second.
   */
  resourcesByLesson?: Record<string, React.ReactNode>;
  /**
   * "cards" is the V3 prototype's Course home (screen 29): each section a card headed by its
   * completed count, each Lesson a row with a state bubble and a chevron. "list" is the compact form
   * the Lesson page's side panel and the public Course page keep.
   */
  variant?: "list" | "cards";
  className?: string;
}) {
  const cards = variant === "cards";
  const [open, setOpen] = React.useState<string[]>(() =>
    initiallyOpenSections(sections, currentLessonID),
  );

  // Moving to another Lesson can move the Student into a different section. Re-opening on that
  // change is what keeps "where I am" visible after a previous/next step in a long Course; it adds
  // to the open set rather than replacing it, so a section the Student opened themselves stays open.
  React.useEffect(() => {
    if (!currentLessonID) return;
    const holder = sections.find((section) =>
      section.lessons.some((lesson) => lesson.lessonID === currentLessonID),
    );
    if (!holder) return;
    setOpen((current) => (current.includes(holder.sectionID) ? current : [...current, holder.sectionID]));
  }, [currentLessonID, sections]);

  if (sections.length === 0) return null;

  return (
    <Accordion
      type="multiple"
      value={open}
      onValueChange={setOpen}
      className={cn("space-y-3", className)}
    >
      {sections.map((section) =>
        section.owned ? (
        <AccordionItem key={section.sectionID} value={section.sectionID}>
          <AccordionTrigger
            headingLevel={headingLevel}
            className={cards ? "px-[18px] py-3.5 text-[1.15rem] data-[state=open]:border-b data-[state=open]:border-border" : "py-4"}
          >
            <span className={cn("flex min-w-0 gap-1", cards ? "flex-1 flex-wrap items-baseline justify-between gap-x-4" : "flex-col")}>
              <span className="min-w-0 break-words">{section.title}</span>
              {section.kept ? (
                <span className="font-sans text-xs font-semibold text-foreground" data-section-access="kept">
                  {labels.sectionKept}
                </span>
              ) : null}
              <span className="font-sans text-xs font-semibold text-muted-foreground">
                {formatLearningInteger(section.completedLessons, locale)}/
                {formatLearningInteger(section.totalLessons, locale)} {labels.completedLessons}
              </span>
            </span>
          </AccordionTrigger>
          <AccordionContent className={cards ? "p-0" : "pt-0"}>
            <ol className={cards ? "divide-y divide-border" : "space-y-2"}>
              {section.lessons.map((lesson) => (
                <li key={lesson.lessonID}>
                  <CurriculumRow
                    courseID={courseID}
                    locale={locale}
                    lesson={lesson}
                    current={lesson.lessonID === currentLessonID}
                    labels={labels}
                    resources={resourcesByLesson?.[lesson.lessonID] ?? null}
                    cards={cards}
                  />
                  {materialsByLesson?.[lesson.lessonID] ? (
                    <div className={cards ? "px-[18px] pb-3" : undefined}>{materialsByLesson[lesson.lessonID]}</div>
                  ) : null}
                </li>
              ))}
            </ol>
          </AccordionContent>
        </AccordionItem>
        ) : (
          <NotOwnedSection
            key={section.sectionID}
            courseID={courseID}
            locale={locale}
            section={section}
            labels={labels}
          />
        ),
      )}
    </Accordion>
  );
}

/**
 * A Section the Student's Section-scoped access does not reach (D-119 item 4).
 *
 * It is shown, not hidden: knowing the rest of the Course exists, and how to get it, is the point of
 * selling it in parts. It discloses only what the public Course page already does — the Section's
 * title and how many Lessons it holds — and links there to buy it or upgrade.
 */
function NotOwnedSection({
  courseID,
  locale,
  section,
  labels,
}: {
  courseID: string;
  locale: "ar" | "en";
  section: CurriculumSection;
  labels: CurriculumLabels;
}) {
  return (
    <div
      data-section-id={section.sectionID}
      data-section-access="not_owned"
      className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-dashed border-border px-4 py-4"
    >
      <span className="flex min-w-0 items-start gap-3">
        <Lock aria-hidden className="mt-0.5 size-[18px] shrink-0 text-muted-foreground" />
        <span className="flex min-w-0 flex-col gap-1">
          <span className="min-w-0 break-words font-display font-bold text-foreground">{section.title}</span>
          <span className="flex flex-wrap gap-x-2 text-xs font-semibold text-muted-foreground">
            <span>{labels.sectionNotOwned}</span>
            <span>
              {formatLearningInteger(section.lessonCount, locale)} {labels.sectionLessons}
            </span>
          </span>
        </span>
      </span>
      <Link
        href={`/${locale}/catalog/${courseID}`}
        className="text-sm font-semibold text-primary underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        {labels.sectionBuy}
      </Link>
    </div>
  );
}

function CurriculumRow({
  courseID,
  locale,
  lesson,
  current,
  labels,
  resources,
  cards = false,
}: {
  courseID: string;
  locale: "ar" | "en";
  lesson: CurriculumLesson;
  current: boolean;
  labels: CurriculumLabels;
  /** The Lesson's own resource control, when the surface asked for one. */
  resources?: React.ReactNode;
  /** The Course home's card row: a state bubble at the start and a chevron at the end. */
  cards?: boolean;
}) {
  const available = lesson.availability === "available";
  // An unavailable Lesson says why in words and with its own icon; its progress state still shows,
  // because a lock never erases what the Student has already watched (D-119 item 6).
  const Icon = available ? stateIcon[lesson.state] : lesson.availability === "locked" ? Lock : Clock;
  const CardIcon = available ? (lesson.state === "completed" ? Check : Play) : lesson.availability === "locked" ? Lock : Clock;
  const stateText =
    lesson.state === "completed"
      ? labels.completed
      : lesson.state === "in-progress"
        ? labels.lessonInProgress
        : labels.lessonNotStarted;
  const availabilityText =
    lesson.availability === "locked"
      ? labels.lessonLocked
      : lesson.availability === "unreleased"
        ? labels.lessonUnreleased
        : null;

  return (
    // The row is a container of two independent controls, not one control. The Lesson link is the
    // whole row minus the resource button; the resource button is a sibling, so opening the files
    // cannot navigate and neither control is nested inside the other.
    <div
      className={cn(
        "flex items-start gap-1 transition-colors",
        !cards && "rounded-md",
        // The current row is marked by weight, a border on the reading edge and a tone — three
        // signals, and the row also says "You are here" in words below.
        current && "border-s-2 border-primary bg-accent",
      )}
    >
      <Link
        href={`/${locale}/learn/courses/${courseID}/lessons/${lesson.lessonID}`}
        aria-current={current ? "location" : undefined}
        // The row's identity and state, readable without parsing localized copy.
        // The Lesson being watched updates here from the Progress write's own
        // response, so a test can prove the outline followed it rather than
        // inferring completion from a word that differs by language.
        data-lesson-id={lesson.lessonID}
        data-lesson-state={lesson.state}
        data-lesson-availability={lesson.availability}
        className={cn(
          "flex min-w-0 flex-1 gap-3 transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
          cards ? "items-center px-[18px] py-3 focus-visible:ring-inset" : "items-start rounded-md px-3 py-2.5",
        )}
      >
        {cards ? (
          <span
            aria-hidden
            className={cn(
              "grid size-8 shrink-0 place-items-center rounded-full",
              available ? "bg-gx-blue-50 text-primary dark:bg-primary/15" : "bg-muted text-muted-foreground",
            )}
          >
            <CardIcon className="size-4" />
          </span>
        ) : (
          <Icon
            aria-hidden
            className={cn(
              "mt-0.5 size-[18px] shrink-0",
              available && lesson.state === "completed" ? "text-primary" : "text-muted-foreground",
            )}
          />
        )}
        <span className="min-w-0 flex-1">
          <span
            className={cn(
              "block break-words text-[15px] text-foreground",
              current ? "font-display font-bold" : "font-medium",
            )}
          >
            {lesson.title}
          </span>
          {/* Spaced, not dot-separated: beside Arabic-Indic digits a middle dot is indistinguishable
              from ٠, and "· ٢ ملفات" read as twenty files rather than two. */}
          <span className="mt-0.5 flex flex-wrap gap-x-2 text-xs text-muted-foreground">
            {availabilityText ? (
              <span className="font-display font-bold text-foreground">{availabilityText}</span>
            ) : null}
            {lesson.kept ? (
              <span className="font-display font-bold text-foreground" data-lesson-kept="true">
                {labels.lessonKept}
              </span>
            ) : null}
            {lesson.archived ? (
              <span className="font-display font-bold text-foreground" data-lesson-archived="true">
                {labels.lessonArchived}
              </span>
            ) : null}
            <span>{stateText}</span>
            {/* Said once. When the row carries its own resource control that control states the
                count, and repeating it here put the same number twice on one line. */}
            {!resources && lesson.materialCount > 0 ? (
              <span>
                {formatLearningInteger(lesson.materialCount, locale)} {labels.files}
              </span>
            ) : null}
            {current ? (
              <span className="font-display font-bold text-primary">{labels.currentLessonLabel}</span>
            ) : null}
          </span>
        </span>
        {cards ? <ChevronRight aria-hidden className="size-[18px] shrink-0 text-muted-foreground rtl:-scale-x-100" /> : null}
      </Link>
      {resources}
    </div>
  );
}
