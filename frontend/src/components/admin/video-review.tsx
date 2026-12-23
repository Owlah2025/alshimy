"use client";

import * as React from "react";
import { Button } from "@/components/ui/button";
import { contentApi, type Item, type VideoDecision } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { Notice, type NoticeValue } from "./notice";
import { useAction } from "./use-action";

const copy = strings.videoReview;

type Choice = { decision: VideoDecision; label: string };

/** The buttons of `contracts/ui-routes.md`. A draft was on nobody's screen, so it stays one. */
function choicesFor(item: Item): Choice[] {
  const draft = item.state === "draft";
  const keep: Choice = { decision: "keep_hidden", label: draft ? copy.keepDraft : copy.keepHidden };
  switch (item.review_reason) {
    case "video_gone":
      return [
        { decision: "publish", label: copy.publishAnyway },
        ...(item.audio ? [{ decision: "audio_only", label: copy.audioOnly } as const] : []),
        keep,
      ];
    case "video_back":
      return [{ decision: "publish", label: draft ? copy.publish : copy.publishAgain }, keep];
    case "not_embeddable":
      return [{ decision: draft ? "keep_hidden" : "publish", label: copy.understood }];
    case null:
      return [];
  }
}

/**
 * What happened to the video of a lesson or lecture, over its form, with what can be done about it
 * (spec 004, D4). Whatever the admin chooses, the site leaves it alone until the video changes again.
 */
export function VideoReview({ item, disabled, onDecided }: { item: Item; disabled: boolean; onDecided: (item: Item) => void }) {
  const [notice, setNotice] = React.useState<NoticeValue>(null);
  const action = useAction();
  const box = React.useRef<HTMLDivElement>(null);

  const decide = ({ decision }: Choice) =>
    void action.run(async () => {
      setNotice(null);
      try {
        const saved = await contentApi.reviewVideo(item, decision);
        const state = item.state === saved.state && saved.state !== "hidden" ? "kept" : saved.state;
        setNotice({ ok: copy.done[state] });
        onDecided(saved);
        // The pressed button is gone; what it did takes its place.
        box.current?.focus();
      } catch (error) {
        setNotice({ error });
      }
    });

  const kind = item.series_id ? "lesson" : "item";
  return (
    // Out of the way while it has nothing to say, but in the page: a live region has to be there first.
    <div ref={box} tabIndex={-1} className={cn("focus:outline-none", item.review_reason || notice ? "flex flex-col gap-2.5" : "sr-only")}>
      {item.review_reason ? (
        <div data-testid="video-review" className="flex flex-col gap-2.5 rounded-[10px] bg-badge-ongoing px-4 py-3">
          <p className="text-small font-medium text-badge-ongoing-foreground">
            {item.review_reason === "video_gone" ? copy.gone[item.state === "draft" ? "draft" : kind] : copy[item.review_reason]}
          </p>
          <div className="flex flex-wrap gap-2">
            {choicesFor(item).map((choice) => (
              <Button
                key={choice.decision}
                type="button"
                variant="secondary"
                size="sm"
                className="bg-card px-3.5 text-small"
                disabled={disabled || action.busy}
                onClick={() => decide(choice)}
              >
                {choice.label}
              </Button>
            ))}
          </div>
        </div>
      ) : null}
      <Notice value={notice} />
    </div>
  );
}
