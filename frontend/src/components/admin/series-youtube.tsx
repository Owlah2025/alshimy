"use client";

import { ChevronDown, ExternalLink } from "lucide-react";
import * as React from "react";
import { Button } from "@/components/ui/button";
import { contentApi, type Series, type SeriesYouTube as YouTube } from "@/lib/api/content";
import { youTubeApi } from "@/lib/api/youtube";
import { countOf } from "@/lib/formatters/count";
import { since } from "@/lib/formatters/since";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { Notice, type NoticeValue } from "./notice";
import { Panel, textButtonClass } from "./panel";
import { SwitchLine } from "./switch-line";
import { useAction } from "./use-action";
import { useNow } from "./use-now";

const copy = strings.seriesYouTube;

/**
 * The playlist behind an imported series (spec 004, D3): the switch of the sync, when it ran, why it
 * could not, and which videos are no lesson.
 */
export function SeriesYouTube({
  series,
  youTube,
  onSaved,
  onSynced,
}: {
  series: Series;
  youTube: YouTube;
  /** The series after the switch was turned, without its lessons. */
  onSaved: (series: Series) => void;
  /** The series after a sync, with its lessons. */
  onSynced: (series: Series) => void;
}) {
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();
  const syncing = useAction();
  const now = useNow(30_000);

  const turn = (on: boolean) =>
    void action.run(async () => {
      setNotice(null);
      try {
        onSaved(await contentApi.updateSeries(series, { sync_enabled: on }));
      } catch (error) {
        setNotice({ error });
      }
    });

  const sync = () =>
    void syncing.run(async () => {
      setNotice(null);
      try {
        const { added, hidden } = await youTubeApi.sync(series.id);
        const words = [
          added > 0 || hidden === 0 ? copy.added(added, countOf(added, "adminLesson")) : null,
          hidden > 0 ? copy.hidden(countOf(hidden, "adminLesson")) : null,
        ];
        setNotice({ ok: words.filter(Boolean).join(" ") });
      } catch (error) {
        setNotice({ error });
      }
      // Also after a failure: it is stored with the series. Without an answer the block stays as it was.
      const fresh = await contentApi.getSeries(series.id).catch(() => null);
      if (fresh) onSynced(fresh);
    });

  const busy = action.busy || syncing.busy;
  return (
    <Panel title={copy.title} testID="series-youtube">
      <a
        href={youTube.playlist_url}
        target="_blank"
        rel="noopener noreferrer"
        className={cn(textButtonClass, "gap-1.5 self-start px-0")}
      >
        {copy.playlist}
        <ExternalLink aria-hidden className="size-4" />
      </a>
      <SwitchLine
        label={strings.playlist.sync}
        hint={copy.syncHint[series.status]}
        checked={youTube.sync_enabled}
        disabled={busy}
        onChange={turn}
      />
      {youTube.problem ? (
        <p data-testid="sync-problem" className="rounded-[10px] bg-badge-youtube px-4 py-3 text-small font-medium text-badge-youtube-foreground">
          {copy.problems[youTube.problem]}
        </p>
      ) : null}
      <div className="flex min-h-11 flex-wrap items-center justify-between gap-x-3 gap-y-2">
        <p data-testid="last-sync" className="text-[13px] text-muted-foreground">
          {youTube.last_synced_at === null ? copy.never : now ? copy.last(since(new Date(youTube.last_synced_at), now)) : null}
        </p>
        {youTube.sync_enabled ? (
          <Button type="button" variant="secondary" size="sm" disabled={busy} onClick={sync}>
            {syncing.busy ? copy.syncing : copy.now}
          </Button>
        ) : null}
      </div>
      <Notice value={notice} />
      {youTube.left_out.length > 0 ? (
        <details className="group rounded-[10px] bg-background px-3">
          <summary className="flex min-h-11 cursor-pointer items-center justify-between gap-3 rounded-sm text-small font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
            {copy.leftOut(youTube.left_out.length)}
            <ChevronDown aria-hidden className="size-4 shrink-0 text-muted-foreground group-open:rotate-180" />
          </summary>
          <ul className="flex flex-col divide-y divide-border border-t border-border">
            {youTube.left_out.map((video) => (
              <li key={video.youtube_id} className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 py-2.5 text-[13px]">
                <span className="min-w-0 break-words">{video.title ?? strings.playlist.noTitle}</span>
                <span className="text-muted-foreground">{strings.playlist.reasons[video.reason]}</span>
              </li>
            ))}
          </ul>
        </details>
      ) : null}
    </Panel>
  );
}
