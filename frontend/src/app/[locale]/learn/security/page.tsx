import { DevicesPanel } from "@/components/account/devices-panel";
import { LearningShell } from "@/components/learning/learning-shell";
import { shellLabels } from "@/components/learning/learning-label-sets";
import { ar } from "@/lib/i18n/dictionaries/ar";
import { en } from "@/lib/i18n/dictionaries/en";

/** The Student's own security surface. Today it is their trusted devices. */
export default async function StudentSecurityPage({
  params,
}: {
  params: Promise<{ locale: string }>;
}) {
  const { locale: requestedLocale } = await params;
  const locale = requestedLocale === "en" ? "en" : "ar";
  const dictionary = locale === "ar" ? ar : en;
  return (
    <LearningShell
      locale={locale}
      dir={locale === "ar" ? "rtl" : "ltr"}
      labels={shellLabels(dictionary)}
    >
      <div className="mx-auto w-full max-w-[1240px] px-4 pb-[72px] pt-4 md:px-7 md:pb-16 md:pt-5">
        <div className="max-w-3xl">
          <DevicesPanel asPage />
        </div>
      </div>
    </LearningShell>
  );
}
