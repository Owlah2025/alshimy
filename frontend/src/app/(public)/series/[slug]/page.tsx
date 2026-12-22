import type { Metadata } from "next";
import { PageMain } from "@/components/public/page-main";
import { PatternBand } from "@/components/public/pattern-band";
import { readSeries } from "@/lib/api/public";
import { strings } from "@/lib/strings";

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const series = await readSeries((await params).slug);
  return { title: series.title };
}

/** `/series/{slug}` (SeriesDetail artboard). */
export default async function SeriesPage({ params }: Props) {
  const series = await readSeries((await params).slug);
  return (
    <>
      <PatternBand back={{ href: "/series", label: strings.public.back }}>
        <h1 className="mt-3 text-h1 text-white">{series.title}</h1>
      </PatternBand>
      <PageMain>
        <p className="text-nav-muted">{series.description}</p>
      </PageMain>
    </>
  );
}
