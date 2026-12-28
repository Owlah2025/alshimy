import type { Metadata } from "next";
import { AccountExits, EndAllSessions } from "@/components/account/account-exits";
import { AfterListening } from "@/components/account/after-listening";
import { BegunSeries } from "@/components/account/begun-series";
import { OwnExams } from "@/components/account/own-exams";
import { ProfileCard } from "@/components/account/profile-card";
import { SessionList } from "@/components/account/session-list";
import { TelegramLine } from "@/components/account/telegram-line";
import { PageHeader } from "@/components/public/page-header";
import { PageMain } from "@/components/public/page-main";
import { PageSection } from "@/components/public/page-section";
import type { MyExam } from "@/lib/api/attempts";
import type { BegunSeries as Series, OwnSession, StudentProfile } from "@/lib/api/identity";
import { formatMoment } from "@/lib/formatters/date";
import { studentRead } from "@/lib/identity/require-student";
import { strings } from "@/lib/strings";

const words = strings.account;
const here = "/me";

/** Of one person, so for no search engine. */
export const metadata: Metadata = { title: strings.layout.account, robots: { index: false, follow: false } };

/**
 * `/me` (Account artboard; D7 to D10). Its exams are read again at each visit, so a running one is never missing here. It stands in the frame of the public pages, so a lesson goes on playing. The awards come
 * with 008.
 */
export default async function AccountPage() {
  // First alone: whoever may not be here costs one question and not three.
  const profile = await studentRead<StudentProfile>("/me", here);
  const [exams, series, sessions] = await Promise.all([
    studentRead<{ data: MyExam[] }>("/me/exams", here),
    studentRead<{ data: Series[] }>("/me/series", here),
    studentRead<{ data: OwnSession[] }>("/sessions", here),
  ]);
  return (
    <>
      <PageHeader title={strings.layout.account} search={false} narrow />
      <PageMain className="pt-4 lg:max-w-[768px]">
        <ProfileCard initial={profile} />
        {profile.telegram ? <TelegramLine initial={profile.telegram} /> : null}
        <PageSection title={strings.attempt.mine.title} className="mt-[22px]">
          <OwnExams exams={exams.data} />
        </PageSection>
        <PageSection title={words.listening.title} className="mt-[22px]">
          <BegunSeries series={series.data} />
          <AfterListening />
        </PageSection>
        <PageSection title={words.devices.title} className="mt-[22px]">
          <p className="mb-2.5 mt-1 text-small leading-[1.7] text-muted-foreground">{strings.settings.sessions.intro}</p>
          <SessionList
            sessions={sessions.data.map(({ id, current, signed_in_at, last_used_at }) => ({
              id,
              current,
              signedIn: formatMoment(signed_in_at),
              lastUsed: formatMoment(last_used_at),
            }))}
          />
          <EndAllSessions />
        </PageSection>
        <AccountExits running={exams.data.some(({ attempts }) => attempts.some(({ state }) => state === "running"))} />
      </PageMain>
    </>
  );
}
