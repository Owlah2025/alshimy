import type { Metadata } from "next";
import { DeletedNote } from "@/components/account/deleted-note";
import { SiteHeader } from "@/components/layout/site-header";
import { CategoryTiles } from "@/components/public/category-tiles";
import { SeriesHero, SiteHero } from "@/components/public/hero";
import { HeroSwitch } from "@/components/public/hero-switch";
import { PageSection } from "@/components/public/page-section";
import { LatestList } from "@/components/public/latest-list";
import { OngoingList } from "@/components/public/ongoing-list";
import { PageMain } from "@/components/public/page-main";
import { PromoHero } from "@/components/public/promo-hero";
import { WeekList } from "@/components/public/week-list";
import { AskSection } from "@/components/questions/ask-section";
import { readHome, readIntake } from "@/lib/api/public";
import { countOf } from "@/lib/formatters/count";
import { todayInCairo } from "@/lib/formatters/relative-day";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

const words = strings.public.home;

/** The front page keeps the site's name as its whole title. */
export async function generateMetadata(): Promise<Metadata> {
  const site = await getSite();
  return { ...pageMetadata(site, { title: site.name, path: "/" }), title: { absolute: site.name } };
}

/**
 * `/` (Main and HomeDesktop artboards; FR-012, spec 004, FR-023, and spec 006, FR-035). A part with nothing to show is left
 * out with its title.
 */
export default async function HomePage() {
  const [home, site, intake] = await Promise.all([readHome(), getSite(), readIntake()]);
  const today = todayInCairo();
  const { latest, week } = home;

  return (
    <>
      <SiteHeader />
      <PageMain
        lead={
          <HeroSwitch live={home.live} renderedAt={home.live ? Date.now() : null}>
            {home.hero.kind === "promo" ? (
              <PromoHero promo={home.hero} />
            ) : home.hero.kind === "series" ? (
              <SeriesHero series={home.hero.series} today={today} />
            ) : (
              <SiteHero site={site} />
            )}
          </HeroSwitch>
        }
        className="flex flex-col gap-7 pt-6 lg:gap-12 lg:pb-14 lg:pt-12"
      >
        <DeletedNote />
        {home.ongoing_series.length > 0 ? (
          <PageSection large title={words.ongoingSeries} more={{ href: "/series", label: words.showAll }}>
            <OngoingList series={home.ongoing_series} today={today} />
          </PageSection>
        ) : null}
        {latest.length + week.length > 0 ? (
          <div className={cn("flex flex-col gap-7 lg:gap-6", latest.length > 0 && week.length > 0 && "lg:grid lg:grid-cols-[minmax(0,2fr)_minmax(320px,1fr)]")}>
            {latest.length > 0 ? (
              <PageSection title={words.latest}>
                <LatestList rows={latest} today={today} />
              </PageSection>
            ) : null}
            {week.length > 0 ? (
              <PageSection title={words.week} more={{ href: "/schedule", label: words.wholeSchedule, className: "lg:hidden" }}>
                <WeekList entries={week} mosqueName={site.mosqueName} />
              </PageSection>
            ) : null}
          </div>
        ) : null}
        {home.categories.length > 0 ? (
          <PageSection title={words.categories}>
            <CategoryTiles categories={home.categories} />
          </PageSection>
        ) : null}
        <AskSection
          questions={home.questions}
          perDay={countOf(intake.daily_limit, "question")}
          gold={home.live === null && home.hero.kind === "none"}
        />
      </PageMain>
    </>
  );
}
