"use client";

import Link from "next/link";
import * as React from "react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { PlaylistPreview, PreviewVideo } from "@/lib/api/youtube";
import { countOf, videoLength } from "@/lib/formatters/count";
import { formatLessonDate } from "@/lib/formatters/lesson-date";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { AdminTable, Cell, RowHead } from "./table";

const copy = strings.playlist;

/** How many rows show before «اعرض الباقي» (AdminImport artboard). */
const firstRows = 10;

/** What is in the playlist: the warnings, and a row for each video (AdminImport artboard, D1, D2). */
export function PlaylistVideos({ preview, fromEnd }: { preview: PlaylistPreview; fromEnd: boolean }) {
  const [all, setAll] = React.useState(false);
  const today = todayInCairo();
  const rows = all ? preview.videos : preview.videos.slice(0, firstRows);
  const hidden = preview.videos.length - rows.length;
  const others = preview.videos.filter((video) => video.other_channel).length;

  return (
    <section aria-label={copy.caption} data-testid="playlist-preview" className="min-w-0 flex-[999_1_560px]">
      <div className="mb-2.5 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 className="min-w-0 break-words font-body text-lg font-semibold text-heading">
          <bdi>{preview.channel.title}</bdi> · <bdi>{preview.title}</bdi>
        </h2>
        <span className="text-[13px] text-muted-foreground">{copy.counts(countOf(preview.total, "video"), preview.importable)}</span>
      </div>
      <div className="mb-3 flex flex-col gap-2 empty:hidden">
        {preview.existing_series ? (
          <Warning>
            {strings.content.errors.PLAYLIST_ALREADY_IMPORTED}
            <Link
              href={`/admin/series/${preview.existing_series.id}`}
              className="ms-2 inline-flex min-h-11 items-center font-semibold underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              {copy.openSeries}
            </Link>
          </Warning>
        ) : null}
        {preview.channel.ours === false ? <Warning>{copy.warnings.channel(preview.channel.title)}</Warning> : null}
        {preview.channel.ours !== false && others > 0 ? (
          <Warning>{copy.warnings.videos(countOf(others, "video"))}</Warning>
        ) : null}
        {preview.newest_first && !preview.existing_series ? <Warning>{copy.warnings.newestFirst}</Warning> : null}
      </div>
      <AdminTable
        caption={copy.caption}
        testID="playlist-table"
        minWidth="sm:min-w-[620px]"
        columns={[
          { label: copy.columns.number, className: "w-[13%] sm:w-[8%]" },
          { label: copy.columns.title, className: "sm:w-[44%]" },
          { label: copy.columns.date, className: "hidden sm:table-cell sm:w-[16%]" },
          { label: copy.columns.length, className: "hidden sm:table-cell sm:w-[12%]" },
          { label: copy.columns.state, className: "w-[37%] sm:w-[20%]" },
        ]}
      >
        {rows.map((video) => (
          <VideoRow
            key={video.position}
            video={video}
            number={video.number !== null && fromEnd ? preview.importable + 1 - video.number : video.number}
            date={video.recorded_at ? formatLessonDate(video.recorded_at, today) : null}
          />
        ))}
      </AdminTable>
      <p className="mt-2.5 text-[13px] text-muted-foreground">
        {hidden > 0 ? copy.more(countOf(hidden, "video")) : copy.order}
      </p>
      {hidden > 0 ? (
        <Button type="button" variant="ghost" size="sm" className="mt-1" onClick={() => setAll(true)}>
          {copy.showAll}
        </Button>
      ) : null}
    </section>
  );
}

function VideoRow({ video, number, date }: { video: PreviewVideo; number: number | null; date: string | null }) {
  const length = video.duration_sec === null ? null : videoLength(video.duration_sec);
  const none = strings.content.none;
  return (
    <tr>
      <Cell>{number ?? none}</Cell>
      <RowHead className={cn(video.left_out && "text-muted-foreground")}>
        <bdi>{video.title ?? copy.noTitle}</bdi>
        {video.other_channel ? (
          <Badge size="sm" variant="quiet" className="ms-2">
            {copy.otherChannel}
          </Badge>
        ) : null}
        {date || length ? (
          <span className="block text-[13px] font-normal text-muted-foreground sm:hidden">
            {[date, length].filter(Boolean).join(" · ")}
          </span>
        ) : null}
        {video.used_in ? (
          <span className="block text-[13px] font-normal text-muted-foreground">
            {copy.usedIn(video.used_in.title, video.used_in.number)}
          </span>
        ) : null}
      </RowHead>
      <Cell className="hidden sm:table-cell">{date ?? none}</Cell>
      <Cell className="hidden sm:table-cell">{length ?? none}</Cell>
      <Cell>
        <Badge size="sm" variant={video.left_out ? "pending" : "completed"} className="whitespace-normal">
          {video.left_out ? copy.leftOut(copy.reasons[video.left_out]) : copy.willImport}
        </Badge>
      </Cell>
    </tr>
  );
}

function Warning({ children }: { children: React.ReactNode }) {
  return (
    <p data-testid="playlist-warning" className="rounded-[10px] bg-badge-ongoing px-4 py-3 text-small font-medium text-badge-ongoing-foreground">
      {children}
    </p>
  );
}
