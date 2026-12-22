import type { PublishState } from "@/lib/api/content";
import { strings } from "@/lib/strings";

/** منشور in green, مسودة and مخفي in grey, as the النشر column of the AdminContent artboard. */
export function StateLabel({ state }: { state: PublishState }) {
  return (
    <span className={state === "published" ? "text-badge-completed-foreground" : "text-muted-foreground"}>
      {strings.content.states[state]}
    </span>
  );
}
