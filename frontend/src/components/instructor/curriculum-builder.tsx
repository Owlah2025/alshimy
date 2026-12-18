"use client";

import React, { useEffect, useRef, useState } from "react";
import {
  closestCenter,
  DndContext,
  DragOverlay,
  KeyboardSensor,
  MouseSensor,
  TouchSensor,
  useSensor,
  useSensors,
  type Announcements,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import {
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronUp,
  Eye,
  FileText,
  GripVertical,
  Layers,
  Lock,
  MoreHorizontal,
  MousePointerClick,
  Play,
  Plus,
  RefreshCw,
  Search,
  Upload,
  Video,
  X,
  type LucideIcon,
} from "lucide-react";
import { useLocale } from "@/lib/i18n/locale-provider";
import type { CourseRevisionWire, LessonWire, SectionWire } from "@/lib/api/catalog";
import type { Dictionary } from "@/lib/i18n/dictionaries/en";
import { formatFils } from "@/lib/formatters/currency";
import { pluralUnit } from "@/lib/i18n/plural";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { EmptyState } from "@/components/common/empty-state";
import { catalogueCopy } from "@/components/catalog/catalogue-copy";
import { V3Badge } from "@/components/v3/v3-badge";
import { LessonVideoUpload } from "./lesson-video-upload";
import { isLessonVideoProcessing } from "./lesson-video-upload-state";
import { LessonResourceUpload } from "./lesson-resource-upload";
import { LessonPublicPreviewToggle } from "./lesson-public-preview-toggle";
import { LessonReleaseControl } from "./lesson-release-control";
import { LessonMoveControl } from "./lesson-move-control";
import { LessonArchiveControl } from "./lesson-archive-control";
import { LessonCopyControl } from "./lesson-copy-control";
import { sectionDeletable } from "./lesson-archive-model";
import { lessonMoveTargets } from "./lesson-move-model";
import { MoveImpactPanel } from "./move-impact-panel";
import { moveIdentity } from "./curriculum-order";
import { activateLesson, resolveCurriculumFocus, type CurriculumFocus } from "./curriculum-focus";
import { lessonFromSearch } from "./builder-steps";
import { writeBuilderAddress } from "./authoring-workflow";
import { SmartMatchingPanel } from "./smart-matching-panel";
import { LessonUploadHoldProvider, useLessonUploadHolds } from "./lesson-upload-hold";


type CurriculumLabels = Dictionary["instructor"]["curriculum"];

function sortableAnnouncements(
  items: { id: string; title: string }[],
  labels: CurriculumLabels,
): Announcements {
  const titleFor = (id: string) => items.find((item) => item.id === id)?.title ?? id;
  const positionFor = (id: string | number) => items.findIndex((item) => item.id === String(id)) + 1;
  return {
    onDragStart: ({ active }) => labels.dragPicked
      .replace("{title}", titleFor(String(active.id))),
    onDragOver: ({ active, over }) => over
      ? labels.dragMoved
          .replace("{title}", titleFor(String(active.id)))
          .replace("{position}", String(positionFor(over.id)))
      : undefined,
    onDragEnd: ({ active, over }) => over
      ? labels.dragDropped
          .replace("{title}", titleFor(String(active.id)))
          .replace("{position}", String(positionFor(over.id)))
      : labels.dragCancelled.replace("{title}", titleFor(String(active.id))),
    onDragCancel: ({ active }) => labels.dragCancelled
      .replace("{title}", titleFor(String(active.id))),
  };
}

export type LessonDraft = { ar: string; en: string };

type ExplorerLabels = Dictionary["instructor"]["v3"];
type InspectorTab = "video" | "notes" | "access" | "more";
const INSPECTOR_TABS: readonly InspectorTab[] = ["video", "notes", "access", "more"];

function titleOf(item: { title_ar: string; title_en: string }, locale: "ar" | "en") {
  return locale === "ar" ? item.title_ar : item.title_en;
}

function lessonUnits(count: number, locale: "ar" | "en") {
  return `${count} ${pluralUnit(count, locale, catalogueCopy[locale].lessonUnit)}`;
}

function sectionPrice(section: SectionWire, locale: "ar" | "en"): string | null {
  return typeof section.price_minor_units === "number" ? formatFils(section.price_minor_units, locale) : null;
}

/**
 * The V3 prototype's curriculum explorer (D-119 item 13): the sections on one side, the open
 * section's lessons in the middle, and the active lesson's inspector — Video, Notes & resources,
 * Access, More — on the other. One section is open and at most one lesson is active.
 */
export function CurriculumBuilder({
  revision,
  courseID,
  busy,
  orderState,
  orderError,
  labels,
  explorer,
  lessonDrafts,
  sectionTitleAr,
  sectionTitleEn,
  onSectionTitleChange,
  onLessonDraftChange,
  onAddSection,
  onAddLesson,
  onDeleteSection,
  onDeleteLesson,
  onReorderSections,
  onReorderLessons,
  onContentChanged,
  onOpenPricing,
}: {
  revision: CourseRevisionWire;
  courseID: string;
  busy: boolean;
  orderState: "IDLE" | "SAVING" | "SAVED" | "FAILED";
  orderError: string | null;
  labels: CurriculumLabels;
  explorer: ExplorerLabels;
  lessonDrafts: Record<string, LessonDraft>;
  sectionTitleAr: string;
  sectionTitleEn: string;
  onSectionTitleChange: (patch: { ar?: string; en?: string }) => void;
  onLessonDraftChange: (sectionID: string, draft: LessonDraft) => void;
  onAddSection: (event: React.FormEvent) => void;
  onAddLesson: (event: React.FormEvent, sectionID: string) => void;
  onDeleteSection: (sectionID: string) => void;
  onDeleteLesson: (lessonID: string) => void;
  onReorderSections: (sectionIDs: string[], movedSectionID: string) => void | Promise<void>;
  onReorderLessons: (sectionID: string, lessonIDs: string[], movedLessonID: string) => void | Promise<void>;
  onContentChanged: () => void | Promise<void>;
  /** Opens the Pricing & access step, where a Section's price is set. */
  onOpenPricing?: () => void;
}) {
  const { locale } = useLocale();
  const sections = revision.sections ?? [];
  const [activeSectionID, setActiveSectionID] = useState<string | null>(null);
  const [query, setQuery] = useState("");
  const [tab, setTab] = useState<InspectorTab>("video");
  // One open Section and at most one active Lesson (D-119 item 13). The first resolution honours a
  // `?lesson=` link; later ones keep the focus through every re-read of the course.
  const [focus, setFocus] = useState<CurriculumFocus>({ sectionID: null, lessonID: null });
  const arrived = useRef(false);
  const previousSections = useRef<SectionWire[] | null>(null);
  const shape = sections.map((section) => `${section.id}:${(section.lessons ?? []).map((lesson) => lesson.id).join(",")}`).join("|");
  useEffect(() => {
    const requested = arrived.current ? null : lessonFromSearch(window.location.search);
    arrived.current = true;
    const previous = previousSections.current;
    previousSections.current = sections;
    setFocus((current) => resolveCurriculumFocus(sections, current, requested, previous));
    // `shape` is the dependency on purpose: the focus is re-resolved when the curriculum's
    // structure changes, not on every refresh that returns the same structure.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [shape]);
  // The address follows the open lesson however it changed (a new lesson opening, a deleted one
  // falling back), so a reload returns to what is on screen. The first pass is the unresolved
  // initial state and must not erase a `?lesson=` link before it is honoured.
  const focusResolved = useRef(false);
  useEffect(() => {
    if (!focusResolved.current) {
      focusResolved.current = true;
      return;
    }
    if (lessonFromSearch(window.location.search) !== focus.lessonID) writeBuilderAddress("CURRICULUM", focus.lessonID);
  }, [focus.lessonID]);
  const changeFocus = (next: CurriculumFocus) => {
    setFocus(next);
    writeBuilderAddress("CURRICULUM", next.lessonID);
  };
  /*
    Below the three-pane width the inspector is not beside the lesson list but under it, after the
    add-lesson form. Opening a lesson there brings its inspector into view and moves focus to its
    title, as the prototype does, so a click or a key press visibly and audibly opens something.
  */
  const revealLesson = useRef<string | null>(null);
  useEffect(() => {
    const lessonID = revealLesson.current;
    if (!lessonID || lessonID !== focus.lessonID) return;
    revealLesson.current = null;
    if (!window.matchMedia("(max-width: 1279.98px)").matches) return;
    const title = document.getElementById(`lesson-editor-title-${lessonID}`);
    if (!title) return;
    title.scrollIntoView({ block: "start" });
    title.focus({ preventScroll: true });
  }, [focus.lessonID]);
  const sectionAnnouncements = sortableAnnouncements(
    sections.map((section) => ({ id: section.id, title: titleOf(section, locale) })),
    labels,
  );
  const sensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 8 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 200, tolerance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const finishSectionDrag = ({ active, over }: DragEndEvent) => {
    setActiveSectionID(null);
    if (busy || !over || active.id === over.id) return;
    const next = moveIdentity(sections.map((section) => section.id), String(active.id), String(over.id));
    void onReorderSections(next, String(active.id));
  };

  /**
   * The one pending destructive action, held as a single value rather than a flag per row.
   * A curriculum can carry hundreds of lessons, and only one of them is ever being confirmed.
   */
  const [pendingDelete, setPendingDelete] = useState<
    { kind: "section"; id: string } | { kind: "lesson"; id: string } | null
  >(null);

  const confirmDelete = () => {
    if (!pendingDelete) return;
    if (pendingDelete.kind === "section") onDeleteSection(pendingDelete.id);
    else onDeleteLesson(pendingDelete.id);
    setPendingDelete(null);
  };

  const holds = useLessonUploadHolds();

  const lessonCount = sections.reduce(
    (total, section) => total + (section.lessons?.length ?? 0),
    0,
  );

  const needle = query.trim().toLocaleLowerCase(locale);
  const matches = (text: string) => text.toLocaleLowerCase(locale).includes(needle);
  const shownSections = sections
    .map((section, index) => ({
      section,
      index,
      hits: needle ? (section.lessons ?? []).filter((lesson) => matches(titleOf(lesson, locale))).length : 0,
    }))
    .filter(({ section, hits }) => !needle || matches(titleOf(section, locale)) || hits > 0);
  const openIndex = sections.findIndex((section) => section.id === focus.sectionID);
  const openSectionWire = openIndex >= 0 ? sections[openIndex] : null;
  // The active lesson's inspector, and — mounted but hidden — any lesson whose upload is still
  // moving bytes, wherever its section is: unmounting an upload control stops the transfer.
  const inspected = sections.flatMap((section) =>
    (section.lessons ?? [])
      .filter((lesson) => lesson.id === focus.lessonID || holds.held.has(lesson.id))
      .map((lesson) => ({ section, lesson })),
  );

  const moveSection = (sectionID: string, by: -1 | 1) => {
    const ids = sections.map((section) => section.id);
    const from = ids.indexOf(sectionID);
    const to = from + by;
    if (busy || from < 0 || to < 0 || to >= ids.length) return;
    void onReorderSections(moveIdentity(ids, sectionID, ids[to]!), sectionID);
  };

  return (
    <LessonUploadHoldProvider value={holds}>
    <section className="space-y-4" aria-labelledby="curriculum-title" data-testid="curriculum">
      {/* The step already carries the visible title; this one names the region. */}
      <div className="sr-only">
        <h3 id="curriculum-title">{labels.title}</h3>
        <p>{labels.lead}</p>
        {sections.length > 0 ? (
          <p data-testid="curriculum-counts">
            {/*
              Label then number, rather than "1 sections". English needs one/other and Arabic needs
              six plural forms; picking one form for both is how "١ أقسام" gets shipped.
            */}
            {labels.sectionCount}: {sections.length} · {labels.lessonCount}: {lessonCount}
          </p>
        ) : null}
      </div>
      {orderState !== "IDLE" ? (
        <p
          className={orderState === "FAILED" ? "text-sm text-destructive" : "text-sm text-muted-foreground"}
          data-testid="curriculum-order-state"
          role={orderState === "FAILED" ? "alert" : "status"}
          aria-live="polite"
        >
          {orderState === "SAVING"
            ? labels.orderSaving
            : orderState === "SAVED"
              ? labels.orderSaved
              : `${labels.orderFailed}${orderError ? ` ${orderError}` : ""}`}
        </p>
      ) : null}

      <div className="grid items-start gap-4 min-[900px]:grid-cols-[minmax(230px,270px)_minmax(0,1fr)] xl:grid-cols-[minmax(250px,300px)_minmax(0,1fr)_minmax(320px,400px)] [&>*]:min-w-0">
        {/* ---------------------------------------------------------------- sections */}
        <div className="rounded-lg border border-border bg-card shadow-sm" data-testid="curriculum-sections">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-[18px] py-3.5">
            <h3 className="font-display text-base font-bold text-foreground">
              {explorer.sectionsHeading} <span className="text-sm font-normal text-muted-foreground">({sections.length})</span>
            </h3>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => document.getElementById("section-title-ar")?.focus()}
              data-testid="add-section-focus"
            >
              <Plus className="size-4" aria-hidden />
              {explorer.addSectionShort}
            </Button>
          </div>
          <div className="px-2.5 pt-2.5">
            <div className="relative">
              <Search className="pointer-events-none absolute start-3 top-1/2 size-[18px] -translate-y-1/2 text-muted-foreground" aria-hidden />
              <input
                type="search"
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder={explorer.searchCurriculum}
                aria-label={explorer.searchCurriculumLabel}
                data-testid="curriculum-search"
                className="min-h-[40px] w-full rounded-md border border-gx-ink-300 bg-card py-2 pe-3 ps-[38px] text-sm focus:border-ring focus:outline-none focus:ring-[3px] focus:ring-ring/35"
              />
            </div>
          </div>
          {sections.length === 0 ? null : (
            <DndContext
              sensors={sensors}
              collisionDetection={closestCenter}
              onDragStart={({ active }) => setActiveSectionID(String(active.id))}
              onDragCancel={() => setActiveSectionID(null)}
              onDragEnd={finishSectionDrag}
              accessibility={{
                screenReaderInstructions: { draggable: labels.dragInstructions },
                announcements: sectionAnnouncements,
              }}
            >
              <SortableContext items={shownSections.map(({ section }) => section.id)} strategy={verticalListSortingStrategy}>
                <ol className="flex flex-col gap-1 p-1.5">
                  {shownSections.map(({ section, index, hits }) => (
                    <SectionItem
                      key={section.id}
                      section={section}
                      index={index}
                      // A filtered list is not the curriculum's order, so it cannot be reordered.
                      busy={busy || needle.length > 0}
                      current={focus.sectionID === section.id}
                      hits={hits}
                      labels={labels}
                      explorer={explorer}
                      locale={locale}
                      onSelect={() => {
                        if (focus.sectionID !== section.id) changeFocus({ sectionID: section.id, lessonID: null });
                      }}
                    />
                  ))}
                  {shownSections.length === 0 ? (
                    <li className="p-2.5 text-sm text-muted-foreground" data-testid="curriculum-search-empty">
                      {explorer.searchNoMatch}
                    </li>
                  ) : null}
                </ol>
              </SortableContext>
              <DragOverlay>
                {activeSectionID ? (
                  <div className="rounded-md border border-primary/40 bg-card px-3 py-2 shadow-lg">
                    <span className="text-sm font-semibold text-foreground">
                      <bdi>{titleOf(sections.find((item) => item.id === activeSectionID) ?? { title_ar: "", title_en: "" }, locale)}</bdi>
                    </span>
                  </div>
                ) : null}
              </DragOverlay>
            </DndContext>
          )}
          <form
            onSubmit={onAddSection}
            data-testid="add-section-form"
            className="space-y-2.5 border-t border-border p-3"
          >
            <Field label={labels.addSectionTitleAr} htmlFor="section-title-ar">
              <Input
                id="section-title-ar"
                lang="ar"
                dir="rtl"
                controlSize="sm"
                value={sectionTitleAr}
                onChange={(event) => onSectionTitleChange({ ar: event.target.value })}
                data-testid="section-title-ar"
              />
            </Field>
            <Field label={labels.addSectionTitleEn} htmlFor="section-title-en">
              <Input
                id="section-title-en"
                lang="en"
                dir="ltr"
                controlSize="sm"
                value={sectionTitleEn}
                onChange={(event) => onSectionTitleChange({ en: event.target.value })}
                data-testid="section-title-en"
              />
            </Field>
            <Button type="submit" size="sm" className="w-full" disabled={busy} data-testid="add-section">
              {labels.addSection}
            </Button>
          </form>
        </div>

        {/* ---------------------------------------------------------------- open section */}
        {openSectionWire ? (
          <SectionPanel
            key={openSectionWire.id}
            section={openSectionWire}
            index={openIndex}
            sectionTotal={sections.length}
            busy={busy}
            labels={labels}
            explorer={explorer}
            locale={locale}
            activeLessonID={focus.lessonID}
            needle={needle}
            draft={lessonDrafts[openSectionWire.id] ?? { ar: "", en: "" }}
            onLessonDraftChange={(draft) => onLessonDraftChange(openSectionWire.id, draft)}
            onAddLesson={(event) => onAddLesson(event, openSectionWire.id)}
            onActivateLesson={(lessonID) => {
              const next = activateLesson(focus, openSectionWire.id, lessonID);
              revealLesson.current = next.lessonID === lessonID ? lessonID : null;
              changeFocus(next);
            }}
            onMove={(by) => moveSection(openSectionWire.id, by)}
            onRequestDelete={() => setPendingDelete({ kind: "section", id: openSectionWire.id })}
            onReorderLessons={onReorderLessons}
            onOpenPricing={onOpenPricing}
          />
        ) : (
          <div className="rounded-lg border border-border bg-card shadow-sm" data-testid="curriculum-empty">
            <EmptyState
              density="compact"
              icon={<Layers className="size-9 text-gx-ink-400" aria-hidden />}
              title={labels.emptyTitle}
              description={labels.emptyBody}
            />
          </div>
        )}

        {/* ---------------------------------------------------------------- inspector */}
        <div className="min-[900px]:col-span-2 xl:sticky xl:top-3 xl:col-span-1">
          {inspected.map(({ section, lesson }) => (
            <LessonInspector
              key={lesson.id}
              lesson={lesson}
              section={section}
              courseID={courseID}
              revisionID={revision.id!}
              busy={busy}
              labels={labels}
              explorer={explorer}
              locale={locale}
              moveTargets={lessonMoveTargets(sections, section.id, locale)}
              active={focus.lessonID === lesson.id}
              held={holds.held.has(lesson.id)}
              tab={tab}
              onTab={setTab}
              onClose={() => changeFocus({ sectionID: focus.sectionID, lessonID: null })}
              onRequestDelete={() => setPendingDelete({ kind: "lesson", id: lesson.id })}
              onContentChanged={onContentChanged}
            />
          ))}
          {focus.lessonID ? null : (
            <div className="rounded-lg border border-border bg-card shadow-sm" data-testid="lesson-inspector-empty">
              <EmptyState
                density="compact"
                icon={<MousePointerClick className="size-9 text-gx-ink-400" aria-hidden />}
                title={explorer.selectLessonTitle}
                description={explorer.selectLessonBody}
              />
            </div>
          )}
        </div>
      </div>

      {revision.id ? (
        <div id="curriculum-bulk-upload" tabIndex={-1} className="scroll-mt-4 focus:outline-none">
          <SmartMatchingPanel
            courseID={courseID}
            revisionID={revision.id}
            sections={sections}
            busy={busy}
            onContentChanged={onContentChanged}
          />
        </div>
      ) : null}

      <MoveImpactPanel courseID={courseID} revision={revision} locale={locale} labels={labels} />

      <ConfirmDialog
        open={pendingDelete !== null}
        onOpenChange={(open) => {
          if (!open) setPendingDelete(null);
        }}
        title={
          pendingDelete?.kind === "lesson"
            ? labels.confirmDeleteLessonTitle
            : labels.confirmDeleteSectionTitle
        }
        body={
          pendingDelete?.kind === "lesson"
            ? labels.confirmDeleteLessonBody
            : labels.confirmDeleteSectionBody
        }
        confirmLabel={labels.confirmDelete}
        cancelLabel={labels.cancel}
        busy={busy}
        onConfirm={confirmDelete}
        testID="curriculum-delete-confirm"
      />
    </section>
    </LessonUploadHoldProvider>
  );
}

function SectionItem({
  section,
  index,
  busy,
  current,
  hits,
  labels,
  explorer,
  locale,
  onSelect,
}: {
  section: SectionWire;
  index: number;
  busy: boolean;
  current: boolean;
  hits: number;
  labels: CurriculumLabels;
  explorer: ExplorerLabels;
  locale: "ar" | "en";
  onSelect: () => void;
}) {
  const lessons = section.lessons ?? [];
  const title = titleOf(section, locale);
  const price = sectionPrice(section, locale);
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: section.id,
    disabled: busy,
  });
  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      data-testid={`section-${section.id}`}
      data-section-id={section.id}
      data-lesson-ids={lessons.map((lesson) => lesson.id).join(" ")}
      className={cn(
        "flex items-center gap-1 rounded-md border border-transparent",
        current ? "border-gx-blue-200 bg-gx-blue-50 dark:border-primary/40 dark:bg-primary/15" : "hover:bg-muted",
        isDragging && "relative z-10 opacity-40",
      )}
    >
      <button
        type="button"
        onClick={onSelect}
        aria-current={current ? "true" : undefined}
        aria-controls="curriculum-open-section"
        data-testid={`section-toggle-${section.id}`}
        className="flex min-w-0 flex-1 items-center gap-2.5 rounded-md py-2.5 ps-3 text-start focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span
          className={cn(
            "grid size-7 shrink-0 place-items-center rounded-lg font-display text-[0.8rem] font-bold",
            current ? "bg-primary text-primary-foreground" : "bg-muted text-foreground",
          )}
        >
          {index + 1}
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate font-semibold text-foreground">
            <bdi>{title}</bdi>
          </span>
          <span className="block text-xs text-muted-foreground">
            {lessonUnits(lessons.length, locale)} ·{" "}
            {price ? <span dir="ltr" className="[unicode-bidi:isolate]">{price}</span> : explorer.noPrice}
            {hits > 0 ? (
              <strong className="text-foreground">
                {" "}
                · {hits} {explorer.matches}
              </strong>
            ) : null}
          </span>
          {section.listed_for_sale === false ? (
            <span className="mt-0.5 flex">
              <V3Badge tone="draft">{explorer.notForSale}</V3Badge>
            </span>
          ) : null}
        </span>
      </button>
      <button
        id={`section-drag-handle-${section.id}`}
        type="button"
        {...attributes}
        {...listeners}
        disabled={busy}
        aria-label={labels.reorderSection.replace("{title}", title)}
        data-testid={`section-drag-handle-${section.id}`}
        className="me-1 inline-flex size-8 shrink-0 cursor-grab touch-none items-center justify-center rounded-md text-gx-ink-400 transition-colors hover:bg-muted hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing disabled:cursor-not-allowed disabled:opacity-50"
      >
        <GripVertical className="size-4" aria-hidden />
      </button>
    </li>
  );
}

function SectionPanel({
  section,
  index,
  sectionTotal,
  busy,
  labels,
  explorer,
  locale,
  activeLessonID,
  needle,
  draft,
  onLessonDraftChange,
  onAddLesson,
  onActivateLesson,
  onMove,
  onRequestDelete,
  onReorderLessons,
  onOpenPricing,
}: {
  section: SectionWire;
  index: number;
  sectionTotal: number;
  busy: boolean;
  labels: CurriculumLabels;
  explorer: ExplorerLabels;
  locale: "ar" | "en";
  activeLessonID: string | null;
  needle: string;
  draft: LessonDraft;
  onLessonDraftChange: (draft: LessonDraft) => void;
  onAddLesson: (event: React.FormEvent) => void;
  onActivateLesson: (lessonID: string) => void;
  onMove: (by: -1 | 1) => void;
  onRequestDelete: () => void;
  onReorderLessons: (sectionID: string, lessonIDs: string[], movedLessonID: string) => void | Promise<void>;
  onOpenPricing?: () => void;
}) {
  const lessons = section.lessons ?? [];
  const title = titleOf(section, locale);
  const price = sectionPrice(section, locale);
  const [draggedLessonID, setDraggedLessonID] = useState<string | null>(null);
  const lessonAnnouncements = sortableAnnouncements(
    lessons.map((lesson) => ({ id: lesson.id, title: titleOf(lesson, locale) })),
    labels,
  );
  const lessonSensors = useSensors(
    useSensor(MouseSensor, { activationConstraint: { distance: 8 } }),
    useSensor(TouchSensor, { activationConstraint: { delay: 200, tolerance: 6 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );
  const finishLessonDrag = ({ active, over }: DragEndEvent) => {
    setDraggedLessonID(null);
    if (busy || !over || active.id === over.id) return;
    const next = moveIdentity(lessons.map((lesson) => lesson.id), String(active.id), String(over.id));
    void onReorderLessons(section.id, next, String(active.id));
  };

  return (
    <div
      id="curriculum-open-section"
      className="rounded-lg border border-border bg-card shadow-sm"
      data-testid={`section-panel-${section.id}`}
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-[18px] py-3.5">
        <div className="min-w-[14rem] flex-1">
          <h3 className="truncate font-display text-[1.05rem] font-bold text-foreground">
            {/* The number is generated, the title is authored — the two must not merge in RTL. */}
            <span>{index + 1}.</span> <bdi>{title}</bdi>
          </h3>
          <p className="flex flex-wrap items-center gap-1.5 text-sm text-muted-foreground">
            <span>{lessonUnits(lessons.length, locale)}</span>
            <span aria-hidden>·</span>
            {onOpenPricing ? (
              <button
                type="button"
                onClick={onOpenPricing}
                className="font-medium text-primary underline underline-offset-2 hover:no-underline"
                data-testid={`section-set-price-${section.id}`}
              >
                {price ? <span dir="ltr" className="[unicode-bidi:isolate]">{price}</span> : explorer.setPrice}
              </button>
            ) : (
              <span>{price ?? explorer.noPrice}</span>
            )}
            {section.listed_for_sale === false ? <V3Badge tone="draft">{explorer.notForSale}</V3Badge> : null}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          <Button
            type="button"
            variant="outline"
            size="icon" className="size-8"
            disabled={busy || index === 0}
            onClick={() => onMove(-1)}
            aria-label={explorer.moveSectionUp}
            data-testid={`section-move-up-${section.id}`}
          >
            <ChevronUp className="size-4" aria-hidden />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="icon" className="size-8"
            disabled={busy || index === sectionTotal - 1}
            onClick={() => onMove(1)}
            aria-label={explorer.moveSectionDown}
            data-testid={`section-move-down-${section.id}`}
          >
            <ChevronDown className="size-4" aria-hidden />
          </Button>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => {
              const target = document.getElementById("curriculum-bulk-upload");
              target?.scrollIntoView({ behavior: "smooth", block: "start" });
              target?.focus({ preventScroll: true });
            }}
            data-testid="curriculum-bulk-upload-open"
          >
            <Upload className="size-4" aria-hidden />
            {explorer.bulkUpload}
          </Button>
          <Button
            type="button"
            size="sm"
            onClick={() => document.getElementById(`lesson-title-ar-${section.id}`)?.focus()}
            data-testid={`add-lesson-focus-${section.id}`}
          >
            <Plus className="size-4" aria-hidden />
            {explorer.addLessonShort}
          </Button>
          {/* A Section holding a published Lesson is never deleted: Students may own it (D-119). */}
          {sectionDeletable(lessons) ? (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={busy}
              onClick={onRequestDelete}
              data-testid={`delete-section-${section.id}`}
              className="text-destructive hover:bg-destructive/10 hover:text-destructive"
            >
              {labels.deleteSection}
            </Button>
          ) : null}
        </div>
      </div>

      <div className="p-[18px]">
        {lessons.length === 0 ? (
          <div data-testid={`section-empty-${section.id}`}>
            <EmptyState
              density="compact"
              icon={<Video className="size-9 text-gx-ink-400" aria-hidden />}
              title={explorer.noLessonsTitle}
              description={explorer.noLessonsBody}
            />
          </div>
        ) : (
          <>
            <p className="mb-2 text-xs text-muted-foreground">{explorer.dragHint}</p>
            <DndContext
              sensors={lessonSensors}
              collisionDetection={closestCenter}
              onDragStart={({ active }) => setDraggedLessonID(String(active.id))}
              onDragCancel={() => setDraggedLessonID(null)}
              onDragEnd={finishLessonDrag}
              accessibility={{
                screenReaderInstructions: { draggable: labels.dragInstructions },
                announcements: lessonAnnouncements,
              }}
            >
              <SortableContext items={lessons.map((lesson) => lesson.id)} strategy={verticalListSortingStrategy}>
                <ol className="flex flex-col gap-2">
                  {lessons.map((lesson, lessonIndex) => (
                    <LessonRow
                      key={lesson.id}
                      lesson={lesson}
                      number={`${index + 1}.${lessonIndex + 1}`}
                      busy={busy}
                      labels={labels}
                      explorer={explorer}
                      locale={locale}
                      active={activeLessonID === lesson.id}
                      highlighted={needle.length > 0 && titleOf(lesson, locale).toLocaleLowerCase(locale).includes(needle)}
                      onActivate={() => onActivateLesson(lesson.id)}
                    />
                  ))}
                </ol>
              </SortableContext>
              <DragOverlay>
                {draggedLessonID ? (
                  <div className="rounded-md border border-primary/40 bg-card px-3 py-2 shadow-lg">
                    <span className="text-sm font-semibold text-foreground">
                      <bdi>{titleOf(lessons.find((item) => item.id === draggedLessonID) ?? { title_ar: "", title_en: "" }, locale)}</bdi>
                    </span>
                  </div>
                ) : null}
              </DragOverlay>
            </DndContext>
          </>
        )}

        <form
          onSubmit={onAddLesson}
          data-testid={`add-lesson-form-${section.id}`}
          className="mt-4 grid grid-cols-1 gap-3 border-t border-border pt-4 lg:grid-cols-[1fr_1fr_auto] lg:items-end"
        >
          <Field label={labels.addLessonTitleAr} htmlFor={`lesson-title-ar-${section.id}`}>
            <Input
              id={`lesson-title-ar-${section.id}`}
              lang="ar"
              dir="rtl"
              controlSize="sm"
              value={draft.ar}
              onChange={(event) => onLessonDraftChange({ ar: event.target.value, en: draft.en })}
              data-testid={`lesson-title-ar-${section.id}`}
            />
          </Field>
          <Field label={labels.addLessonTitleEn} htmlFor={`lesson-title-en-${section.id}`}>
            <Input
              id={`lesson-title-en-${section.id}`}
              lang="en"
              dir="ltr"
              controlSize="sm"
              value={draft.en}
              onChange={(event) => onLessonDraftChange({ ar: draft.ar, en: event.target.value })}
              data-testid={`lesson-title-en-${section.id}`}
            />
          </Field>
          <Button
            type="submit"
            variant="outline"
            size="sm"
            disabled={busy}
            data-testid={`add-lesson-${section.id}`}
          >
            {labels.addLesson}
          </Button>
        </form>
      </div>
    </div>
  );
}

/** What a lesson's video is, in words: attached, still processing, or missing. */
function lessonVideo(lesson: LessonWire) {
  const processing = isLessonVideoProcessing(lesson.video_asset_version_id, lesson.video_asset_state);
  const hasVideo = Boolean(lesson.video_asset_version_id) &&
    !processing &&
    (!lesson.video_asset_state || lesson.video_asset_state === "READY");
  return { hasVideo, processing };
}

function LessonBadges({
  lesson,
  labels,
  explorer,
  marked = true,
}: {
  lesson: LessonWire;
  labels: CurriculumLabels;
  explorer: ExplorerLabels;
  /**
   * Whether these badges carry the lesson's test anchors. The lesson's row is the one place that
   * reports its state; the inspector repeats the badges for the eye only, so an anchor names one node.
   */
  marked?: boolean;
}) {
  const { hasVideo, processing } = lessonVideo(lesson);
  return (
    <>
      {/*
        The state, not the identifier. An attached video is a completeness fact, not a success, so
        it stays ink; a missing or processing one is the thing to act on, so it is a pill.
      */}
      <span
        data-testid={marked ? (hasVideo ? `lesson-video-ref-${lesson.id}` : `lesson-video-none-${lesson.id}`) : undefined}
        data-video-attached={hasVideo ? "true" : "false"}
        className="inline-flex"
      >
        {hasVideo ? (
          <span className="inline-flex items-center gap-1 text-xs font-semibold text-foreground">
            <Check className="size-3.5 shrink-0" aria-hidden />
            {labels.videoAttached}
          </span>
        ) : processing ? (
          <V3Badge tone="info" icon={RefreshCw}>{labels.videoProcessing}</V3Badge>
        ) : (
          <V3Badge tone="locked" icon={Video}>{labels.videoMissing}</V3Badge>
        )}
      </span>
      {lesson.release_state === "LOCKED" ? <V3Badge tone="locked" icon={Lock}>{explorer.temporarilyLocked}</V3Badge> : null}
      {lesson.release_state === "UNRELEASED" ? <V3Badge tone="soon">{explorer.notReleased}</V3Badge> : null}
      {lesson.allow_public_preview ? <V3Badge tone="accent" icon={Eye}>{explorer.freePreview}</V3Badge> : null}
      {lesson.archived ? (
        <V3Badge tone="archived" data-testid={marked ? `lesson-archived-${lesson.id}` : undefined}>
          {labels.archivedBadge}
        </V3Badge>
      ) : null}
    </>
  );
}

function LessonRow({
  lesson,
  number,
  busy,
  labels,
  explorer,
  locale,
  active,
  highlighted,
  onActivate,
}: {
  lesson: LessonWire;
  number: string;
  busy: boolean;
  labels: CurriculumLabels;
  explorer: ExplorerLabels;
  locale: "ar" | "en";
  active: boolean;
  highlighted: boolean;
  onActivate: () => void;
}) {
  const title = titleOf(lesson, locale);
  const resources = (lesson.files ?? []).length;
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: lesson.id,
    disabled: busy,
  });

  return (
    <li
      ref={setNodeRef}
      style={{ transform: CSS.Transform.toString(transform), transition }}
      data-testid={`lesson-${lesson.id}`}
      className={cn(
        "flex items-center gap-2.5 rounded-md border bg-card px-3 py-2.5",
        active ? "border-primary shadow-[inset_0_0_0_1px_hsl(var(--primary))]" : "border-border hover:border-gx-ink-300",
        highlighted && "outline outline-2 -outline-offset-1 outline-gx-orange",
        isDragging && "relative z-10 opacity-40",
      )}
    >
      <button
        id={`lesson-drag-handle-${lesson.id}`}
        type="button"
        {...attributes}
        {...listeners}
        disabled={busy}
        aria-label={labels.reorderLesson.replace("{title}", title)}
        data-testid={`lesson-drag-handle-${lesson.id}`}
        className="inline-flex h-8 w-[22px] shrink-0 cursor-grab touch-none items-center justify-center rounded-md text-gx-ink-400 transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring active:cursor-grabbing disabled:cursor-not-allowed disabled:opacity-50"
      >
        <GripVertical className="size-[18px]" aria-hidden />
      </button>
      <span dir="ltr" className="w-[34px] shrink-0 font-mono text-[0.78rem] text-muted-foreground [unicode-bidi:isolate]">
        {number}
      </span>
      <button
        type="button"
        onClick={onActivate}
        aria-expanded={active}
        aria-controls={`lesson-editor-${lesson.id}`}
        data-testid={`lesson-open-${lesson.id}`}
        className="flex min-w-0 flex-1 items-center gap-2 rounded-md text-start focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span className="min-w-0 flex-1">
          <span className="block truncate font-semibold text-foreground">
            <bdi>{title}</bdi>
          </span>
          <span className="mt-0.5 flex flex-wrap items-center gap-1">
            <LessonBadges lesson={lesson} labels={labels} explorer={explorer} />
            {resources > 0 ? (
              <span className="text-xs text-muted-foreground">
                · {resources} {explorer.files}
              </span>
            ) : null}
          </span>
        </span>
        <span className="sr-only">{explorer.openLesson.replace("{title}", title)}</span>
        <ChevronLeft className="size-4 shrink-0 text-muted-foreground ltr:rotate-180" aria-hidden />
      </button>
    </li>
  );
}

function LessonInspector({
  lesson,
  section,
  courseID,
  revisionID,
  busy,
  labels,
  explorer,
  locale,
  moveTargets,
  active,
  held,
  tab,
  onTab,
  onClose,
  onRequestDelete,
  onContentChanged,
}: {
  lesson: LessonWire;
  section: SectionWire;
  courseID: string;
  revisionID: string;
  busy: boolean;
  labels: CurriculumLabels;
  explorer: ExplorerLabels;
  locale: "ar" | "en";
  moveTargets: { id: string; title: string }[];
  active: boolean;
  /** An upload is running in this lesson's editor: keep it mounted, hidden, while another is active. */
  held: boolean;
  tab: InspectorTab;
  onTab: (tab: InspectorTab) => void;
  onClose: () => void;
  onRequestDelete: () => void;
  onContentChanged: () => void | Promise<void>;
}) {
  const { hasVideo, processing } = lessonVideo(lesson);
  const labMaterials = (lesson.files ?? []).filter((file) => file.kind === "LAB_MATERIAL");
  const title = titleOf(lesson, locale);
  const tabLabel: Record<InspectorTab, string> = {
    video: explorer.tabVideo,
    notes: explorer.tabNotes,
    access: explorer.tabAccess,
    more: explorer.tabMore,
  };
  const tabIcon: Record<InspectorTab, LucideIcon> = {
    video: Video,
    notes: FileText,
    access: Lock,
    more: MoreHorizontal,
  };
  const tabID = (key: InspectorTab) => `lesson-tab-${key}-${lesson.id}`;
  const panelID = (key: InspectorTab) => `lesson-panel-${key}-${lesson.id}`;
  const onTabKey = (event: React.KeyboardEvent<HTMLButtonElement>, key: InspectorTab) => {
    if (!["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) return;
    event.preventDefault();
    const at = INSPECTOR_TABS.indexOf(key);
    const forward = (event.key === "ArrowRight") !== (locale === "ar");
    const next =
      event.key === "Home"
        ? 0
        : event.key === "End"
          ? INSPECTOR_TABS.length - 1
          : (at + (forward ? 1 : -1) + INSPECTOR_TABS.length) % INSPECTOR_TABS.length;
    onTab(INSPECTOR_TABS[next]!);
    document.getElementById(tabID(INSPECTOR_TABS[next]!))?.focus();
  };

  return (
    <>
      {active || held ? (
      <div id={`lesson-editor-${lesson.id}`} hidden={!active} data-testid={`lesson-editor-${lesson.id}`} className="rounded-lg border border-border bg-card shadow-sm">
        <div className="flex items-start justify-between gap-3 border-b border-border px-[18px] py-3.5">
          <div className="min-w-0 flex-1">
            <p className="text-xs text-muted-foreground">
              {explorer.lessonEyebrow} · <bdi>{titleOf(section, locale)}</bdi>
            </p>
            <h3
              id={`lesson-editor-title-${lesson.id}`}
              tabIndex={-1}
              className="font-display text-[1.08rem] font-bold leading-snug text-foreground focus-visible:outline-none"
            >
              <bdi>{title}</bdi>
            </h3>
            <div className="mt-1 flex flex-wrap items-center gap-1">
              <LessonBadges lesson={lesson} labels={labels} explorer={explorer} marked={false} />
            </div>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="icon" className="size-8"
            onClick={onClose}
            aria-label={explorer.closeLesson}
            data-testid={`lesson-close-${lesson.id}`}
          >
            <X className="size-4" aria-hidden />
          </Button>
        </div>
        <div role="tablist" aria-label={explorer.lessonDetails} className="flex gap-1 overflow-x-auto border-b border-border px-2.5 [scrollbar-width:none]">
          {INSPECTOR_TABS.map((key) => {
            const Icon = tabIcon[key];
            return (
              <button
                key={key}
                type="button"
                role="tab"
                id={tabID(key)}
                aria-controls={panelID(key)}
                aria-selected={tab === key}
                tabIndex={tab === key ? 0 : -1}
                onClick={() => onTab(key)}
                onKeyDown={(event) => onTabKey(event, key)}
                data-testid={`lesson-tab-${key}`}
                className={cn(
                  "-mb-px inline-flex items-center gap-1.5 whitespace-nowrap border-b-2 px-3.5 py-2.5 text-[0.88rem] font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                  tab === key ? "border-primary text-primary" : "border-transparent text-muted-foreground hover:text-foreground",
                )}
              >
                <Icon className="size-4" aria-hidden />
                {tabLabel[key]}
              </button>
            );
          })}
        </div>

        {/* Every panel stays mounted: switching tabs must not unmount an upload that is moving bytes. */}
        <div role="tabpanel" id={panelID("video")} aria-labelledby={tabID("video")} hidden={tab !== "video"} className="space-y-3 p-[18px]">
          <div
            className={cn(
              "relative grid aspect-video place-items-center overflow-hidden rounded-md",
              hasVideo
                ? "bg-[linear-gradient(135deg,#0d1b2a,#1d3557)] text-white"
                : "bg-[repeating-linear-gradient(135deg,#f3f5f8_0_12px,#eaeef3_12px_24px)] text-gx-ink-700",
            )}
            aria-hidden
          >
            {hasVideo ? (
              <span className="grid size-14 place-items-center rounded-full bg-white/15">
                <Play className="size-[26px]" />
              </span>
            ) : (
              <span className="flex flex-col items-center gap-1.5 p-4 text-center">
                {processing ? <RefreshCw className="size-6" /> : <Video className="size-6" />}
                <strong className="text-sm">{processing ? labels.videoProcessing : labels.videoMissing}</strong>
              </span>
            )}
          </div>
          {lesson.media_copy_state ? (
            <p
              role="status"
              className="rounded-md bg-muted px-3 py-2 text-xs text-muted-foreground"
              data-testid={`lesson-media-copy-${lesson.media_copy_state.toLowerCase()}`}
            >
              {lesson.media_copy_state === "PENDING" ? labels.copyMediaPending : labels.copyMediaFailed}
            </p>
          ) : null}
          {lesson.media_copy_state === "PENDING" ? null : <LessonVideoUpload
            courseID={courseID}
            revisionID={revisionID}
            lessonID={lesson.id}
            assetVersionID={lesson.video_asset_version_id}
            assetState={lesson.video_asset_state}
            locale={locale}
            onAttached={onContentChanged}
          />}
        </div>

        <div role="tabpanel" id={panelID("notes")} aria-labelledby={tabID("notes")} hidden={tab !== "notes"} className="space-y-3 p-[18px]">
          {/* Lab Materials are shown but not editable here: D-088 covers Lesson video and Lesson
              Resources only. The kind is named, not printed as its enum. */}
          {labMaterials.length > 0 ? (
            <div>
              <p className="font-display text-[11px] font-bold uppercase tracking-wide text-muted-foreground">
                {labels.labMaterials}
              </p>
              <ul className="mt-1 flex flex-wrap gap-1.5">
                {labMaterials.map((file) => (
                  <li
                    key={file.id}
                    className="max-w-full truncate rounded-pill bg-muted px-2 py-0.5 text-xs text-muted-foreground"
                  >
                    <bdi>{locale === "ar" ? file.display_name_ar : file.display_name_en}</bdi>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          <LessonResourceUpload
            courseID={courseID}
            revisionID={revisionID}
            lessonID={lesson.id}
            locale={locale}
            files={lesson.files ?? []}
            onChanged={onContentChanged}
          />
        </div>

        <div role="tabpanel" id={panelID("access")} aria-labelledby={tabID("access")} hidden={tab !== "access"} className="space-y-3 p-[18px]">
          {/* The free-preview decision sits with the lesson it belongs to. */}
          <LessonPublicPreviewToggle
            courseID={courseID}
            revisionID={revisionID}
            lessonID={lesson.id}
            allowPublicPreview={Boolean(lesson.allow_public_preview)}
            // Deliberately NOT `hasVideo`, which also requires READY. A video that is still
            // processing is the ordinary case while a course is being built, and disabling the
            // control then would force the Instructor to come back and tick it again after
            // processing — the step people forget. The intent is recorded now; public playback
            // fails closed until the video is READY.
            hasVideo={Boolean(lesson.video_asset_version_id)}
            videoState={lesson.video_asset_state}
            locale={locale}
            labels={labels}
            onChanged={onContentChanged}
          />
          {/* Release is a live action on the Lesson, not part of this revision (D-119 item 6). */}
          <LessonReleaseControl
            courseID={courseID}
            lessonID={lesson.id}
            releaseState={lesson.release_state}
            locale={locale}
            labels={labels}
            onChanged={onContentChanged}
          />
        </div>

        <div role="tabpanel" id={panelID("more")} aria-labelledby={tabID("more")} hidden={tab !== "more"} className="space-y-3 p-[18px]">
          {/* A move edits this draft; Students see it once the revision is published (D-119 item 9). */}
          <LessonMoveControl
            courseID={courseID}
            revisionID={revisionID}
            lessonID={lesson.id}
            targets={moveTargets}
            disabled={busy}
            locale={locale}
            labels={labels}
            onMoved={onContentChanged}
          />
          {/* Archive is live and permanent too; it replaces delete for a published Lesson (D-119). */}
          <LessonArchiveControl
            courseID={courseID}
            lesson={lesson}
            locale={locale}
            labels={labels}
            onArchived={onContentChanged}
          />
          {/* Copy writes another Course's draft only (D-119 item 10). */}
          <LessonCopyControl courseID={courseID} lessonID={lesson.id} locale={locale} labels={labels} />
          {/* Published Lessons are archived above, never deleted (D-119). */}
          {lesson.published ? null : (
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={busy}
              onClick={onRequestDelete}
              data-testid={`delete-lesson-${lesson.id}`}
              className="text-destructive hover:bg-destructive/10 hover:text-destructive"
            >
              {labels.deleteLesson}
            </Button>
          )}
        </div>
      </div>
      ) : null}
    </>
  );
}
