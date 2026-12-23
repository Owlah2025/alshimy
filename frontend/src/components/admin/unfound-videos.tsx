"use client";

import { useRouter } from "next/navigation";
import * as React from "react";
import { youTubeApi, type UnfoundVideos as Question } from "@/lib/api/youtube";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";
import { MissingVideos } from "./missing-videos";

const copy = strings.missingVideos;

/**
 * The question of the daily check over السلاسل والدروس, when more lessons and lectures of the site are without
 * their videos than it hides by itself in a day (spec 004, FR-018). The browser asks for it, so the lists do not
 * wait for a question that is hardly ever there.
 */
export function UnfoundVideos() {
  const router = useRouter();
  const [question, setQuestion] = React.useState<Question | null>(null);
  const read = React.useCallback(async () => {
    const fresh = await youTubeApi.missing().catch(() => null);
    if (fresh) setQuestion(fresh);
  }, []);
  React.useEffect(() => void read(), [read]);

  return (
    <MissingVideos
      className="mt-4"
      question={copy.siteQuestion(countOf(question?.limit ?? 0, "adminLesson"))}
      lessons={(question?.lessons ?? []).map(({ id, number, title, series_title }) => ({
        id,
        number,
        title,
        belongsTo: series_title ?? copy.lecture,
      }))}
      confirm={youTubeApi.confirmAllMissing}
      refresh={async () => {
        await read();
        router.refresh();
      }}
    />
  );
}
