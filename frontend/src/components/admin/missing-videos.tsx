"use client";

import { ChevronDown } from "lucide-react";
import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { contentApi, type Series } from "@/lib/api/content";
import { youTubeApi } from "@/lib/api/youtube";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { Notice, type NoticeValue } from "./notice";
import { useAction } from "./use-action";

const copy = strings.missingVideos;

/**
 * The question over the lessons when most of a series has no video any more (spec 004, FR-016): the
 * site hid nothing, because so many at once is more often a mistake than a wish. YouTube is asked
 * again before anything is hidden.
 */
export function MissingVideos({
  series,
  beforeAsking,
  onChanged,
}: {
  series: Series;
  /** Runs the question at once, or after the admin has let go of an edit that is not saved. */
  beforeAsking: (ask: () => void) => void;
  onChanged: (series: Series) => void;
}) {
  const [asking, setAsking] = React.useState(false);
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();
  const box = React.useRef<HTMLDivElement>(null);
  const missing = series.missing?.lessons ?? [];
  const count = missing.length;
  const lessons = countOf(count, "adminLesson");

  const hide = () =>
    void action.run(async () => {
      setNotice(null);
      try {
        const { hidden } = await youTubeApi.confirmMissing(series.id, count);
        setNotice({ ok: hidden === 0 ? copy.back : copy.hidden(countOf(hidden, "adminLesson")) });
      } catch (error) {
        setNotice({ error });
      }
      setAsking(false);
      // YouTube was asked, so the list may be another one also after a refusal.
      const fresh = await contentApi.getSeries(series.id).catch(() => null);
      if (fresh) onChanged(fresh);
      box.current?.focus();
    });

  return (
    // Out of the way while it has nothing to say, but in the page: a live region has to be there first.
    <div ref={box} tabIndex={-1} className={cn("focus:outline-none", count > 0 || notice ? "mb-4 flex flex-col gap-2.5" : "sr-only")}>
      {count > 0 ? (
        <section
          aria-label={copy.title}
          data-testid="missing-videos"
          className="flex flex-col gap-2.5 rounded-lg bg-badge-ongoing px-4 py-3 text-badge-ongoing-foreground"
        >
          <p className="text-small font-medium">{copy.question}</p>
          <details className="group rounded-[10px] bg-card px-3 text-foreground">
            <summary className="flex min-h-11 cursor-pointer items-center justify-between gap-3 rounded-sm text-small font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
              {copy.list(lessons)}
              <ChevronDown aria-hidden className="size-4 shrink-0 text-muted-foreground group-open:rotate-180" />
            </summary>
            <ol className="flex max-h-72 flex-col divide-y divide-border overflow-y-auto border-t border-border">
              {missing.map((lesson) => (
                <li key={lesson.id} className="flex gap-3 py-2.5 text-[13px]">
                  <span className="w-8 shrink-0 text-muted-foreground">{lesson.number}</span>
                  <span className="min-w-0 break-words">{lesson.title}</span>
                </li>
              ))}
            </ol>
          </details>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            className="self-start bg-card px-3.5 text-small"
            disabled={action.busy}
            onClick={() => beforeAsking(() => setAsking(true))}
          >
            {copy.hide(lessons)}
          </Button>
        </section>
      ) : null}
      <Notice value={notice} />
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={copy.confirmTitle(lessons)}
        body={copy.confirmBody}
        confirmLabel={copy.hide(lessons)}
        cancelLabel={strings.content.cancel}
        busy={action.busy}
        onConfirm={hide}
      />
    </div>
  );
}
