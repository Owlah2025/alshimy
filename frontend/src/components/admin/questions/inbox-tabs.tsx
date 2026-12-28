import type { Inbox, InboxTab } from "@/lib/api/admin-questions";
import { inboxHref } from "@/lib/questions/inbox";
import { strings } from "@/lib/strings";
import { AdminTabs } from "../admin-tabs";

const words = strings.inbox;

const publishParts = ["to_publish", "published"] as const;

/** The parts of the inbox, each with what it holds (D12). «النشر» has two parts of its own. */
export function InboxTabs({ active, category, counts }: { active: InboxTab; category?: string; counts: Inbox["counts"] }) {
  const publishing = publishParts.some((part) => part === active);
  return (
    <>
      <AdminTabs
        dense
        label={words.tabsAria}
        tabs={[
          ...(["new", "drafts", "answered", "closed"] as const).map((tab) => ({
            href: inboxHref({ tab, category }),
            label: words.tabs[tab],
            active: tab === active,
            count: counts[tab],
          })),
          { href: inboxHref({ tab: "to_publish", category }), label: words.tabs.publish, active: publishing, count: counts.to_publish },
        ]}
      />
      {publishing ? (
        <AdminTabs
          dense
          label={words.publishAria}
          tabs={publishParts.map((part) => ({
            href: inboxHref({ tab: part, category }),
            label: words.publishTabs[part],
            active: part === active,
            count: counts[part],
          }))}
        />
      ) : null}
    </>
  );
}
