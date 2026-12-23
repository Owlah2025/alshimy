import * as React from "react";
import { strings } from "@/lib/strings";
import { openItems, settingsTabs, type SettingsTab } from "@/components/layout/navigation";
import { AdminTabs } from "./admin-tabs";
import { PageHeader } from "./page-header";

const copy = strings.settings;

/** The head of the AdminSettings artboard, the same over every tab. الأسئلة comes with 006. */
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
        tabs={openItems<(typeof settingsTabs)[number]>(settingsTabs).map(({ id, href }) => ({
          href,
          label: copy.tabs[id],
          active: id === active,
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
