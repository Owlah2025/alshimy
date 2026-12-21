import Link from "next/link";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

export const contentTabs = ["series", "items", "taxonomy", "trash"] as const;
export type ContentTab = (typeof contentTabs)[number];

export function contentTabHref(tab: ContentTab): string {
  return tab === "series" ? "/admin/series" : `/admin/series?tab=${tab}`;
}

/** The four parts of السلاسل والدروس, drawn as the tabs of the AdminSettings artboard. */
export function ContentTabs({ active }: { active: ContentTab }) {
  return (
    <nav aria-label={strings.content.tabsAria} className="mt-[18px] flex flex-wrap gap-1 border-b border-border">
      {contentTabs.map((tab) => (
        <Link
          key={tab}
          href={contentTabHref(tab)}
          aria-current={tab === active ? "page" : undefined}
          className={cn(
            "-mb-px inline-flex h-11 items-center border-b-2 px-4 text-[15px] font-semibold focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
            tab === active ? "border-primary text-heading" : "border-transparent text-muted-foreground hover:text-foreground",
          )}
        >
          {strings.content.tabs[tab]}
        </Link>
      ))}
    </nav>
  );
}
