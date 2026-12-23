import type { Metadata } from "next";
import { AdminsList } from "@/components/admin/admins-list";
import { ScheduleList } from "@/components/admin/schedule-list";
import { SettingsForm } from "@/components/admin/settings-form";
import { SettingsHeader, settingsTabs, type SettingsTab } from "@/components/admin/settings-tabs";
import { ComingSoon } from "@/components/layout/coming-soon";
import type { LiveStatus } from "@/lib/api/admin-live";
import { adminGet } from "@/lib/api/admin-server";
import type { Series } from "@/lib/api/content";
import type { ScheduleEntry } from "@/lib/api/schedule";
import type { AdminEntry, SiteSettings } from "@/lib/api/settings";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.settings.title };

type Query = Record<string, string | string[] | undefined>;

/** `/admin/settings`: الإعدادات, five tabs (AdminSettings artboard; `contracts/ui-routes.md` of 002 and 003). */
export default async function Page({ searchParams }: { searchParams: Promise<Query> }) {
  const query = await searchParams;
  const tab: SettingsTab = settingsTabs.find((name) => name === query.tab) ?? "general";
  if (tab === "general" || tab === "channels") {
    const [settings, live] = await Promise.all([
      adminGet<SiteSettings>("/site-settings"),
      tab === "channels" ? adminGet<LiveStatus>("/live") : null,
    ]);
    // Keyed, so each tab starts from what is stored now.
    return <SettingsForm key={tab} tab={tab} initial={settings} youTubeConnected={live?.detection.connected} />;
  }
  if (tab === "schedule") return <ScheduleTab />;
  return (
    <>
      <SettingsHeader active={tab} />
      <div className="mt-[18px] max-w-[760px]">
        {tab === "admins" ? <AdminsTab /> : <ComingSoon title={strings.settings.tabs.questions} variant="admin" level="h2" />}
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
  const { data, limit } = await adminGet<{ data: AdminEntry[]; limit: number }>("/admins");
  return <AdminsList initial={data} limit={limit} />;
}
