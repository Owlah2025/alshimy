"use client";

import * as React from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { Upload } from "lucide-react";
import { EmptyState } from "@/components/common/empty-state";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { contentApi, type Item, type Series, type Term } from "@/lib/api/content";
import { youTubeApi } from "@/lib/api/youtube";
import { strings } from "@/lib/strings";
import { useFilms, useUploads } from "@/lib/upload/upload-provider";
import { cn } from "@/lib/utils";
import { LessonPanel } from "./lesson-panel";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { MissingVideos } from "./missing-videos";
import { PageHeader } from "./page-header";
import { SeriesForm } from "./series-form";
import { SeriesYouTube } from "./series-youtube";
import { StateLabel, WithReview } from "./state-label";
import { AdminTable, Cell, RowHead, rowActionClass } from "./table";
import { SoundCell, useHasVideoBadge, VideoBadges } from "./video-badges";

const copy = strings.content.series;
/** The white buttons of the artboard's header: a sand border and navy text at weight 500. */
const quietAction = "border-input bg-card px-4 text-small font-medium text-primary dark:text-foreground";

type Selection = { kind: "series" } | { kind: "new" } | { kind: "lesson"; id: string };

/** The column «الفيديو» of one lesson. */
function VideoCell({ lesson, onTint }: { lesson: Item; onTint: boolean }) {
  if (useHasVideoBadge(lesson)) {
    return (
      <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <VideoBadges item={lesson} onTint={onTint} />
      </span>
    );
  }
  if (!lesson.audio) return copy.noMedia;
  return (
    <Badge size="sm" className="px-2" variant="quiet">
      {copy.video.none}
    </Badge>
  );
}

const noLessons: Item[] = [];

/** A lesson the server returned after a change takes its place, and the counts follow. */
function withLessons(series: Series, lessons: Item[]): Series {
  const sorted = [...lessons].sort((a, b) => (a.number ?? 0) - (b.number ?? 0));
  return {
    ...series,
    lessons: sorted,
    lesson_count: sorted.length,
    published_lesson_count: sorted.filter((lesson) => lesson.state === "published").length,
  };
}

/**
 * The series editor (AdminContent artboard): the head with its badges and actions, the lessons table,
 * and beside it the panel of the selected lesson, of a new one, or of the series itself.
 */
export function SeriesEditor({
  initial,
  categories,
  examOpen,
  lessonNumber,
}: {
  initial: Series;
  categories: Term[];
  /** The series has a published exam, which waits while the series goes on. */
  examOpen: boolean;
  /** From `?lesson=`: the lesson to open. The latest one opens without it. */
  lessonNumber: number | null;
}) {
  const router = useRouter();
  const guard = useLeaveGuard();
  const [series, setSeries] = React.useState(initial);
  const lessons = series.lessons ?? noLessons;
  useFilms(lessons, (itemID, change) =>
    setSeries((current) => ({ ...current, lessons: current.lessons?.map((lesson) => (lesson.id === itemID ? change(lesson) : lesson)) })),
  );
  const [selection, setSelection] = React.useState<Selection>(() => {
    const first = lessons.find((lesson) => lesson.number === lessonNumber) ?? lessons.at(-1);
    return first ? { kind: "lesson", id: first.id } : { kind: "series" };
  });
  // A new choice starts a new panel. A new lesson that was just saved keeps its panel, with the
  // result of the save in it.
  const [panelKey, setPanelKey] = React.useState(0);
  const heading = React.useRef<HTMLHeadingElement>(null);
  const moveFocus = React.useRef(false);

  React.useEffect(() => {
    if (!moveFocus.current) return;
    moveFocus.current = false;
    heading.current?.focus();
  }, [panelKey]);

  const open = (next: Selection) => {
    moveFocus.current = true;
    setPanelKey((key) => key + 1);
    setSelection(next);
  };
  const select = (next: Selection) => guard.leave(() => open(next));

  // «افتح الدرس» in the line at the bottom, for a lesson of this page.
  const { onOpen } = useUploads();
  const openLesson = React.useRef<(itemID: string) => boolean>(() => false);
  React.useEffect(() => {
    openLesson.current = (itemID) => {
      if (!lessons.some((lesson) => lesson.id === itemID)) return false;
      if (selection.kind !== "lesson" || selection.id !== itemID) select({ kind: "lesson", id: itemID });
      else heading.current?.focus();
      return true;
    };
  });
  React.useEffect(() => onOpen((itemID) => openLesson.current(itemID)), [onOpen]);

  // A change to the series answers without its lessons, which it did not touch.
  const keepLessons = (saved: Series) => setSeries((current) => withLessons(saved, current.lessons ?? []));

  // What YouTube changed. The version stays the one this page has read, so another admin's edit in the
  // meantime is still a conflict for the form of the series.
  const takeFresh = (fresh: Series) =>
    setSeries((current) =>
      withLessons({ ...current, youtube: fresh.youtube, sync_problem: fresh.sync_problem, missing: fresh.missing }, fresh.lessons ?? []),
    );

  const selected = selection.kind === "lesson" ? (lessons.find((lesson) => lesson.id === selection.id) ?? null) : null;
  const panelClass = "flex-[1_1_340px]";

  return (
    <>
      <PageHeader
        crumb={
          <>
            <Link href="/admin/series" className="text-primary hover:underline">
              {copy.crumb}
            </Link>{" "}
            ‹ {series.category_name}
          </>
        }
        title={series.title}
        actions={
          <>
            <Button asChild variant="secondary" size="sm" className={quietAction}>
              <Link href={`/admin/series/${series.id}/bulk-audio`}>
                <Upload aria-hidden />
                {copy.bulkAudio}
              </Link>
            </Button>
            <Button asChild variant="secondary" size="sm" className={quietAction}>
              <Link href={`/admin/exams/${series.id}`}>{copy.exam}</Link>
            </Button>
            <Button type="button" variant="secondary" size="sm" className={quietAction} aria-pressed={selection.kind === "series"} onClick={() => select({ kind: "series" })}>
              {copy.details}
            </Button>
            <Button type="button" size="sm" className="text-small" onClick={() => select({ kind: "new" })}>
              {copy.addLesson}
            </Button>
          </>
        }
      >
        <Badge size="sm" variant={series.status}>
          {strings.content.status[series.status]}
        </Badge>
        {series.award_type !== "none" ? (
          <Badge size="sm" variant="award">
            {strings.content.awardBadge[series.award_type]}
          </Badge>
        ) : null}
        <Badge size="sm" variant="category">
          {series.sync_enabled ? copy.synced : series.youtube ? copy.syncOff : copy.manual}
        </Badge>
        {series.state !== "published" ? (
          <Badge size="sm" variant="quiet">
            {strings.content.states[series.state]}
          </Badge>
        ) : null}
      </PageHeader>

      <div className="mt-[22px] flex flex-wrap items-start gap-5">
        <div className="min-w-0 flex-[999_1_520px]">
          <MissingVideos
            question={strings.missingVideos.question}
            lessons={series.missing?.lessons ?? []}
            confirm={(expected) => youTubeApi.confirmMissing(series.id, expected)}
            // The answer changes the lesson in the panel too, so the panel starts again before and after.
            beforeAsking={(ask) =>
              guard.leave(() => {
                setPanelKey((key) => key + 1);
                ask();
              })
            }
            refresh={async () => {
              const fresh = await contentApi.getSeries(series.id).catch(() => null);
              if (!fresh) return;
              takeFresh(fresh);
              setPanelKey((key) => key + 1);
            }}
          />
          {lessons.length === 0 ? (
            <EmptyState headingLevel={2} title={copy.noLessons} description={copy.noLessonsBody} />
          ) : (
            <AdminTable
              caption={copy.lessonsCaption}
              testID="lessons-table"
              columns={[
                { label: copy.columns.number, className: "w-[7%]" },
                { label: copy.columns.lesson, className: "w-[39%]" },
                { label: copy.columns.video, className: "w-[20%]" },
                { label: copy.columns.audio, className: "w-[17%]" },
                { label: copy.columns.state, className: "w-[17%]" },
              ]}
            >
              {lessons.map((lesson) => {
                const on = lesson.id === selected?.id;
                return (
                  <tr key={lesson.id} className={on ? "bg-badge-ongoing" : undefined}>
                    <Cell className="text-small">{lesson.number}</Cell>
                    <RowHead className={on ? "font-semibold" : undefined}>
                      <WithReview needed={lesson.review_reason !== null} onTint={on}>
                        <button type="button" aria-pressed={on} className={rowActionClass} onClick={() => (on ? undefined : select({ kind: "lesson", id: lesson.id }))}>
                          {lesson.title}
                        </button>
                      </WithReview>
                    </RowHead>
                    <Cell>
                      <VideoCell lesson={lesson} onTint={on} />
                    </Cell>
                    <Cell className="break-words">
                      <SoundCell item={lesson} />
                    </Cell>
                    <Cell>
                      <StateLabel state={lesson.state} />
                    </Cell>
                  </tr>
                );
              })}
            </AdminTable>
          )}
        </div>

        {selection.kind === "series" ? (
          <div className={cn("flex min-w-0 flex-col gap-5", panelClass)}>
            {series.youtube ? (
              <SeriesYouTube
                series={series}
                youTube={series.youtube}
                onSaved={keepLessons}
                onSynced={takeFresh}
              />
            ) : null}
            <SeriesForm
              key={panelKey}
              series={series}
              categories={categories}
              examOpen={examOpen}
              onSaved={keepLessons}
              onDeleted={() => router.push("/admin/series")}
              onDirty={guard.setDirty}
              headingRef={heading}
            />
          </div>
        ) : (
          <LessonPanel
            key={panelKey}
            context={{ kind: "lesson", series }}
            item={selected}
            onSaved={(item) => {
              setSeries((current) => {
                const rest = (current.lessons ?? []).filter((lesson) => lesson.id !== item.id);
                return withLessons(current, [...rest, item]);
              });
              if (!selected) setSelection({ kind: "lesson", id: item.id });
            }}
            onSeries={setSeries}
            onDeleted={(item) => {
              const rest = lessons.filter((lesson) => lesson.id !== item.id);
              setSeries((current) => withLessons(current, rest));
              const next = rest.at(-1);
              open(next ? { kind: "lesson", id: next.id } : { kind: "series" });
            }}
            onDirty={guard.setDirty}
            headingRef={heading}
            className={panelClass}
          />
        )}
      </div>
      {guard.dialog}
    </>
  );
}
