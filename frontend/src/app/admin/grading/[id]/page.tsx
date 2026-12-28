import { AttemptSheet } from "@/components/admin/grading/attempt-sheet";
import { readAttempt } from "@/lib/api/admin-server";
import { clockInCairo } from "@/lib/formatters/relative-day";
import { strings } from "@/lib/strings";

/** `/admin/grading/[id]`: one attempt. While it runs nobody reads along (FR-032). */
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const attempt = await readAttempt((await params).id);
  if ("ends_at" in attempt) {
    return (
      <p data-testid="still-running" className="rounded-lg border border-border bg-card px-[18px] py-4 text-small">
        {strings.grading.running(clockInCairo(new Date(attempt.ends_at)))}
      </p>
    );
  }
  return <AttemptSheet key={attempt.id} initial={attempt} />;
}
