"use client";

import Link from "next/link";
import { PlayIcon } from "@/components/player/icons";
import { useSeriesProgress } from "@/components/player/use-listening";
import { HeardBar } from "@/components/public/heard-bar";
import { Button } from "@/components/ui/button";
import { lessonHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";

const words = strings.public.series;

type Series = { id: string; slug: string };

/** The main button of a series: the first lesson that this device did not hear (SeriesDetail artboard; FR-022). */
export function ContinueButton({ series, first }: { series: Series; first: number }) {
  const progress = useSeriesProgress(series);
  const number = progress?.next ?? first;
  return (
    <Button asChild variant="gold" className="flex-1 text-[15px] focus-visible:ring-sh-gold-300 lg:flex-none lg:px-8">
      <Link href={lessonHref(series.slug, number)}>
        <PlayIcon size={16} />
        {progress?.begun ? words.goOn(number) : words.start(number)}
      </Link>
    </Button>
  );
}

/** «سمعت 2 من 42» under the description. */
export function SeriesHeard({ series }: { series: Series }) {
  return <HeardBar progress={useSeriesProgress(series)} words={words.heard} className="mt-3.5 max-w-[760px]" />;
}
