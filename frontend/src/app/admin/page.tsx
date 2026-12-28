import type { Metadata } from "next";
import { BoardScreen } from "@/components/admin/dashboard/board-screen";
import { adminGet } from "@/lib/api/admin-server";
import type { Board } from "@/lib/api/dashboard";
import { getSite } from "@/lib/site-settings";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.admin.items.dashboard };

/** `/admin`: «الرئيسية» of the panel (`specs/006-ask-the-sheikh/contracts/ui-routes.md`). */
export default async function Page() {
  const [board, site] = await Promise.all([adminGet<Board>("/dashboard"), getSite()]);
  const readMS = Date.now();
  // Keyed: a visit that comes back to the page begins with its new numbers.
  return <BoardScreen key={readMS} initial={board} readMS={readMS} sheikh={site.sheikhShortName} />;
}
