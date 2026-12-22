import { strings } from "@/lib/strings";
import { AdminTabs } from "./admin-tabs";

export const contentTabs = ["series", "items", "taxonomy", "trash"] as const;
export type ContentTab = (typeof contentTabs)[number];

export function contentTabHref(tab: ContentTab): string {
  return tab === "series" ? "/admin/series" : `/admin/series?tab=${tab}`;
}

/** The four parts of السلاسل والدروس. */
export function ContentTabs({ active }: { active: ContentTab }) {
  return (
    <AdminTabs
      label={strings.content.tabsAria}
      tabs={contentTabs.map((tab) => ({ href: contentTabHref(tab), label: strings.content.tabs[tab], active: tab === active }))}
    />
  );
}
