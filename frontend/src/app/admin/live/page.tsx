import type { Metadata } from "next";
import { LiveScreen } from "@/components/admin/live-screen";
import { PageHeader } from "@/components/admin/page-header";
import type { LiveStatus } from "@/lib/api/admin-live";
import { adminGet } from "@/lib/api/admin-server";
import type { Promo } from "@/lib/api/promos";
import { strings } from "@/lib/strings";

const title = strings.admin.items.live;

export const metadata: Metadata = { title };

/** `/admin/live`: البث والإعلانات (`specs/004-youtube/contracts/ui-routes.md`). */
export default async function Page() {
  const [status, promos] = await Promise.all([adminGet<LiveStatus>("/live"), adminGet<{ data: Promo[] }>("/promos")]);
  return (
    <>
      <PageHeader title={title} subtitle={strings.liveScreen.subtitle} />
      <LiveScreen initial={status} promos={promos.data} />
    </>
  );
}
