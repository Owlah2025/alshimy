import type { Metadata } from "next";
import { ItemPage } from "@/components/admin/item-page";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.content.item.newTitle };

/** `/admin/items/new`: a new standalone item (`contracts/ui-routes.md`). */
export default function Page() {
  return <ItemPage id={null} />;
}
