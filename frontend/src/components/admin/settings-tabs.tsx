import * as React from "react";
import { strings } from "@/lib/strings";
import { AdminTabs } from "./admin-tabs";
import { PageHeader } from "./page-header";

const copy = strings.settings;

export const settingsTabs = ["general", "admins", "channels", "questions", "schedule"] as const;
export type SettingsTab = (typeof settingsTabs)[number];

/** The head of the AdminSettings artboard, the same over every tab. */
export function SettingsHeader({
  active,
  actions,
  onNavigate,
}: {
  active: SettingsTab;
  actions?: React.ReactNode;
  onNavigate?: (href: string) => void;
}) {
  return (
    <>
      <PageHeader title={copy.title} subtitle={copy.subtitle} actions={actions} />
      <AdminTabs
        dense
        label={copy.tabsAria}
        onNavigate={onNavigate}
        tabs={settingsTabs.map((tab) => ({
          href: tab === "general" ? "/admin/settings" : `/admin/settings?tab=${tab}`,
          label: copy.tabs[tab],
          active: tab === active,
        }))}
      />
    </>
  );
}

/** The white card each tab sits in. */
export function SettingsCard({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <section aria-label={label} className="flex flex-col gap-3.5 rounded-lg border border-border bg-card p-[18px]" data-testid="settings-card">
      {children}
    </section>
  );
}
