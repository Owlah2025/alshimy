"use client";

import { useRouter } from "next/navigation";
import type { Term } from "@/lib/api/content";
import { useLeaveGuard } from "@/components/common/leave-guard";
import { SeriesForm } from "./series-form";

/** The new-series form; once created, its editor opens so lessons can be added. */
export function NewSeries({ categories }: { categories: Term[] }) {
  const router = useRouter();
  const guard = useLeaveGuard();
  return (
    <SeriesForm
      series={null}
      categories={categories}
      onDirty={guard.setDirty}
      onSaved={(series) => router.push(`/admin/series/${series.id}`)}
      className="mt-5 max-w-[560px]"
    />
  );
}
