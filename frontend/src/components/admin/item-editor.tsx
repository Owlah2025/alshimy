"use client";

import * as React from "react";
import { useRouter } from "next/navigation";
import type { Item, Term } from "@/lib/api/content";
import { useFilms } from "@/lib/upload/upload-provider";
import { contentTabHref } from "./content-tabs";
import { LessonPanel } from "./lesson-panel";
import { useLeaveGuard } from "@/components/common/leave-guard";

/** A standalone item's page: the lesson panel with a type and علم, on its own (FR-005, FR-023). */
export function ItemEditor({ initial, types, categories }: { initial: Item | null; types: Term[]; categories: Term[] }) {
  const router = useRouter();
  const guard = useLeaveGuard();
  const [item, setItem] = React.useState(initial);
  const items = React.useMemo(() => (item ? [item] : []), [item]);
  useFilms(items, (_, change) => setItem((current) => (current ? change(current) : current)));
  return (
    <LessonPanel
      context={{ kind: "item", types, categories }}
      item={item}
      onSaved={(saved) => {
        setItem(saved);
        // The address becomes the item's own without loading it again, so the panel keeps its state.
        if (!item) window.history.replaceState(null, "", `/admin/items/${saved.id}`);
      }}
      onDeleted={() => router.push(contentTabHref("items"))}
      onDirty={guard.setDirty}
      className="mt-5 max-w-[560px]"
    />
  );
}
