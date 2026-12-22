import type { Metadata } from "next";
import { ItemPage } from "@/components/admin/item-page";
import { strings } from "@/lib/strings";

export const metadata: Metadata = { title: strings.content.item.edit };

/** `/admin/items/[id]`: the standalone item editor (`contracts/ui-routes.md`). */
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  return <ItemPage id={(await params).id} />;
}
