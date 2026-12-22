import type { Metadata } from "next";
import Link from "next/link";
import { EmptyState } from "@/components/common/empty-state";
import { MosqueCard } from "@/components/public/mosque-card";
import { NoticeBox } from "@/components/public/notice-box";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { ScheduleRow } from "@/components/public/schedule-row";
import { Button } from "@/components/ui/button";
import { readSchedule } from "@/lib/api/public";
import { pageMetadata } from "@/lib/seo/metadata";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

const title = strings.layout.items.schedule;
const words = strings.public.schedule;

export async function generateMetadata(): Promise<Metadata> {
  return pageMetadata(await getSite(), { title, path: "/schedule" });
}

/** `/schedule` (Schedule artboard). From 1024px the mosque stands beside the week, as the week does on `/`. */
export default async function SchedulePage() {
  const { mosque, notices, entries } = await readSchedule();
  return (
    <>
      <PageHeader title={title} search={false} />
      <PageMain className="flex flex-col gap-3 lg:grid lg:grid-cols-[minmax(0,2fr)_minmax(320px,1fr)] lg:items-start lg:gap-6">
        {mosque ? <MosqueCard mosque={mosque} className="lg:col-start-2" /> : null}
        <div className="lg:col-start-1 lg:row-start-1">
          {notices.length > 0 ? (
            <div className="mb-3.5 flex flex-col gap-2.5">
              {notices.map((notice, index) => (
                <NoticeBox key={index}>{notice}</NoticeBox>
              ))}
            </div>
          ) : null}
          {entries.length > 0 ? (
            <>
              <ul className="flex flex-col gap-2.5">
                {entries.map((entry, index) => (
                  <ScheduleRow key={index} entry={entry} />
                ))}
              </ul>
              <p className="mx-1 mt-3.5 text-caption leading-[1.7] text-muted-foreground">{words.prayerTimes}</p>
            </>
          ) : (
            <EmptyState
              headingLevel={2}
              title={words.empty}
              action={
                <Button asChild variant="secondary" size="sm">
                  <Link href="/series">{strings.public.library.showAll}</Link>
                </Button>
              }
            />
          )}
        </div>
      </PageMain>
    </>
  );
}
