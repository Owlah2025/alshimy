import type { Metadata } from "next";
import { redirect } from "next/navigation";
import { PageHeader } from "@/components/admin/page-header";
import { InboxScreen } from "@/components/admin/questions/inbox-screen";
import { InboxTabs } from "@/components/admin/questions/inbox-tabs";
import { IntakeSwitch } from "@/components/admin/questions/intake-switch";
import type { Inbox } from "@/lib/api/admin-questions";
import { adminGet } from "@/lib/api/admin-server";
import type { Term } from "@/lib/api/content";
import type { SiteSettings } from "@/lib/api/settings";
import { inboxHref, inboxView } from "@/lib/questions/inbox";
import { strings } from "@/lib/strings";

const words = strings.inbox;

export const metadata: Metadata = { title: words.title };

type Query = Record<string, string | string[] | undefined>;

/** `/admin/questions`: the inbox (`specs/006-ask-the-sheikh/contracts/ui-routes.md`), in one column on a computer too (D12). */
export default async function Page({ searchParams }: { searchParams: Promise<Query> }) {
  const view = inboxView(await searchParams);
  const [inbox, categories, settings] = await Promise.all([
    adminGet<Inbox>("/questions", { tab: view.tab, category: view.category, page: String(view.page) }),
    adminGet<{ data: Term[] }>("/categories"),
    adminGet<SiteSettings>("/site-settings"),
  ]);
  // The last page is gone once its questions are closed.
  const pages = Math.max(1, Math.ceil(inbox.total / inbox.page_size));
  if (view.page > pages) redirect(inboxHref({ ...view, page: pages }));
  return (
    <div className="max-w-[760px]">
      <PageHeader title={words.title} subtitle={words.subtitle} />
      <InboxTabs active={view.tab} category={view.category} counts={inbox.counts} />
      {/* Keyed: another part of the inbox begins without a search and without chosen questions. */}
      <InboxScreen key={view.tab} view={view} inbox={inbox} categories={categories.data.map(({ id, name }) => ({ id, name }))} />
      <IntakeSwitch initial={{ open: settings.question_intake_open, message: settings.question_closed_message }} />
    </div>
  );
}
