import Link from "next/link";
import { Container } from "@/components/layout/container";
import { Button } from "@/components/ui/button";
import type { SiteConfig } from "@/config/site";
import type { HeroSeries } from "@/lib/api/public-types";
import { countOf, totalLength } from "@/lib/formatters/count";
import { relativeDay } from "@/lib/formatters/relative-day";
import { seriesHref } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.home;

type Fact = { label: string; value: string; number?: boolean; award?: boolean };

/** At most four facts beside the title; one that is not known is left out (Q13). */
function heroFacts(series: HeroSeries, today: string): Fact[] {
  const award = words.award[series.award_type];
  const facts: (Fact | null)[] = [
    { label: words.lessons, value: String(series.lesson_count), number: true },
    series.total_duration_sec === null || series.total_duration_sec < 3600
      ? null
      : { label: words.hours, value: String(Math.round(series.total_duration_sec / 3600)), number: true },
    { label: words.category, value: series.category.name },
    award ? { label: words.awardLabel, value: award, award: true } : null,
    series.last_lesson_on ? { label: words.lastLesson, value: relativeDay(series.last_lesson_on, today) } : null,
  ];
  return facts.filter((fact) => fact !== null).slice(0, 4);
}

function HeroBand({ children }: { children: React.ReactNode }) {
  return (
    <section className="bg-pattern text-sh-ivory" data-testid="hero">
      <Container className="px-4 pb-6 pt-5 lg:grid lg:grid-cols-2 lg:items-center lg:gap-10 lg:py-12">{children}</Container>
    </section>
  );
}

const title = "mt-3.5 text-h1 text-white lg:mt-[18px] lg:text-[52px] lg:leading-[1.3]";
const text = "mt-1.5 text-[15px] leading-[1.7] text-on-navy-muted lg:mt-2.5 lg:max-w-[520px] lg:text-lg lg:leading-[1.8]";

/**
 * The series that opens the front page (Main and HomeDesktop artboards, the state without a live
 * stream), with one button until 005 has exams, and its facts beside it from 1024px (D8).
 */
export function SeriesHero({ series, today }: { series: HeroSeries; today: string }) {
  const facts = [countOf(series.lesson_count, "lesson")];
  if (series.total_duration_sec !== null) facts.push(totalLength(series.total_duration_sec));
  return (
    <HeroBand>
      <div>
        <p className="inline-flex rounded-pill border border-sh-gold-500 px-3 py-[3px] text-caption font-medium text-sh-gold-300 lg:px-3.5 lg:py-1 lg:text-sm">
          {words.heroStatus[series.status]}
        </p>
        <h1 className={title}>{series.title}</h1>
        <p className={cn(text, "line-clamp-4 whitespace-pre-line")}>{series.description || facts.join(" · ")}</p>
        <Button asChild variant="gold" className="mt-[18px] text-[15px] focus-visible:ring-sh-gold-300 lg:mt-6 lg:h-[50px] lg:px-6 lg:text-base">
          <Link href={seriesHref(series.slug)}>{words.openSeries}</Link>
        </Button>
      </div>
      <dl className="hidden grid-cols-2 gap-3.5 lg:grid">
        {heroFacts(series, today).map((fact) => (
          <div key={fact.label} className={cn("rounded-lg border p-[18px]", fact.award ? "border-sh-gold-500" : "border-on-navy-border")}>
            <dt className={cn("text-caption", fact.award ? "text-sh-gold-300" : "text-on-navy-muted")}>{fact.label}</dt>
            <dd className={cn("font-semibold leading-[1.6] text-white", fact.number ? "text-[30px]" : "text-2xl leading-[1.8]")}>{fact.value}</dd>
          </div>
        ))}
      </dl>
    </HeroBand>
  );
}

/** The front page before anything is published: the site's name and the line under it (FR-013). */
export function SiteHero({ site }: { site: SiteConfig }) {
  return (
    <HeroBand>
      <div>
        <h1 className="text-h1 text-white lg:text-[52px] lg:leading-[1.3]">{site.name}</h1>
        <p className={text}>{site.mosqueLine}</p>
      </div>
    </HeroBand>
  );
}
