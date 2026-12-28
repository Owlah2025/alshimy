import type { Metadata } from "next";
import { AdminsList } from "@/components/admin/admins-list";
import { OwnSessions } from "@/components/admin/own-sessions";
import { QuestionSettingsForm } from "@/components/admin/question-settings-form";
import { ScheduleList } from "@/components/admin/schedule-list";
import { SettingsForm } from "@/components/admin/settings-form";
import { SettingsHeader } from "@/components/admin/settings-tabs";
import { StudentsScreen } from "@/components/admin/students/students-screen";
import { settingsTabs, type SettingsTab } from "@/components/layout/navigation";
import type { LiveStatus } from "@/lib/api/admin-live";
import { adminGet, ownSessions } from "@/lib/api/admin-server";
import type { Series } from "@/lib/api/content";
import type { ScheduleEntry } from "@/lib/api/schedule";
import type { AdminEntry, SiteSettings } from "@/lib/api/settings";
import { formatMoment } from "@/lib/formatters/date";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.settings.title };

type Query = Record<string, string | string[] | undefined>;

/** `/admin/settings`: الإعدادات and its tabs (AdminSettings artboard; `contracts/ui-routes.md` of 002, 003 and 006). */
export default async function Page({ searchParams }: { searchParams: Promise<Query> }) {
  const query = await searchParams;
  const tab: SettingsTab = settingsTabs.find(({ id }) => id === query.tab)?.id ?? "general";
  if (tab === "general" || tab === "channels") {
    const [settings, live] = await Promise.all([
      adminGet<SiteSettings>("/site-settings"),
      tab === "channels" ? adminGet<LiveStatus>("/live") : null,
    ]);
    // Keyed, so each tab starts from what is stored now.
    return <SettingsForm key={tab} tab={tab} initial={settings} youTubeConnected={live?.detection.connected} />;
  }
  if (tab === "questions") return <QuestionSettingsForm initial={await adminGet<SiteSettings>("/site-settings")} />;
  if (tab === "schedule") return <ScheduleTab />;
  if (tab === "students") {
    return (
      <>
        <SettingsHeader active={tab} />
        <div className="mt-[18px] max-w-[760px]">
          <StudentsScreen />
        </div>
      </>
    );
  }
  return (
    <>
      <SettingsHeader active={tab} />
      <div className="mt-[18px] max-w-[760px]">
        <AdminsTab />
      </div>
    </>
  );
}

async function ScheduleTab() {
  const [entries, series] = await Promise.all([
    adminGet<{ data: ScheduleEntry[] }>("/schedule"),
    adminGet<{ data: Series[] }>("/series", { state: "published" }),
  ]);
  return <ScheduleList initial={entries.data} series={series.data.map(({ id, title }) => ({ id, title }))} />;
}

async function AdminsTab() {
  const [{ data, limit }, sessions] = await Promise.all([
    adminGet<{ data: AdminEntry[]; limit: number }>("/admins"),
    ownSessions(),
  ]);
  return (
    <div className="flex flex-col gap-[18px]">
      <AdminsList initial={data} limit={limit} />
      <OwnSessions
        sessions={sessions.map(({ id, current, signed_in_at, last_used_at }) => ({
          id,
          current,
          signedIn: formatMoment(signed_in_at),
          lastUsed: formatMoment(last_used_at),
        }))}
      />
    </div>
  );
}
