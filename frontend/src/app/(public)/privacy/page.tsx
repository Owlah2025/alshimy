import type { Metadata } from "next";
import { PageMain } from "@/components/public/page-main";
import { PageSection } from "@/components/public/page-section";
import { PatternBand } from "@/components/public/pattern-band";
import { pageMetadata } from "@/lib/seo/metadata";
import { getContactEmail, getSite } from "@/lib/site-settings";
import { ADDRESS_DAYS, SIGN_UP_HOURS } from "@/lib/identity/kept";
import { DETAILS_DAYS } from "@/lib/questions/form";
import { strings } from "@/lib/strings";

const words = strings.public.privacy;
const title = strings.layout.footer.privacy;

const YOUTUBE_TERMS = "https://www.youtube.com/t/terms";
const GOOGLE_PRIVACY = "https://policies.google.com/privacy";

const linkClass =
  "rounded-sm font-medium text-primary underline underline-offset-4 hover:text-heading focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring";

export async function generateMetadata(): Promise<Metadata> {
  return pageMetadata(await getSite(), { title, path: "/privacy", description: words.intro });
}

/**
 * `/privacy` (About artboard, D12): what the site keeps, and that it uses YouTube's services, as YouTube asks of
 * every site that does (FR-038). Whoever stores something new about a person adds it here.
 */
export default async function PrivacyPage() {
  const contact = await getContactEmail();
  const sections: { title: string; text: React.ReactNode }[] = [
    words.noAccount,
    words.device,
    words.account,
    words.exams,
    { title: words.deleting.title, text: words.deleting.text(ADDRESS_DAYS, SIGN_UP_HOURS) },
    { title: words.asked.title, text: words.asked.text(DETAILS_DAYS) },
    words.counts,
    words.logs,
    {
      title: words.players.title,
      text: (
        <>
          {words.players.text}
          <a href={YOUTUBE_TERMS} className={linkClass}>
            {words.players.terms}
          </a>
          {words.players.between}
          <a href={GOOGLE_PRIVACY} className={linkClass}>
            {words.players.policy}
          </a>
          {words.players.after}
        </>
      ),
    },
    words.services,
  ];
  if (contact) {
    sections.push({
      title: words.contact.title,
      text: (
        <>
          {words.contact.text}
          <a href={`mailto:${contact}`} dir="ltr" className={linkClass}>
            {contact}
          </a>
          .
        </>
      ),
    });
  }
  return (
    <>
      <PatternBand back={{ href: "/", label: strings.public.back }}>
        <div className="text-center">
          <h1 className="text-h1 text-white lg:text-display">{title}</h1>
          <p className="mt-1 text-sm text-on-navy-muted lg:text-base">{words.intro}</p>
        </div>
      </PatternBand>
      <PageMain className="flex flex-col gap-5 pt-5 lg:max-w-[768px]">
        {sections.map((section) => (
          <PageSection key={section.title} title={section.title}>
            <p className="mt-2 rounded-lg border border-border bg-card p-3.5 text-[15px] leading-[1.85] lg:p-6 lg:text-base lg:leading-[1.9]">
              {section.text}
            </p>
          </PageSection>
        ))}
      </PageMain>
    </>
  );
}
