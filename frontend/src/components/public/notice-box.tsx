import { AlertCircle } from "lucide-react";

/** A notice of the schedule, for as long as it is in force (Schedule artboard). */
export function NoticeBox({ children }: { children: React.ReactNode }) {
  return (
    <p role="note" className="flex gap-2.5 rounded-lg border border-destructive/25 bg-badge-youtube px-3.5 py-3 text-sm text-badge-youtube-foreground">
      <AlertCircle className="size-5 shrink-0" strokeWidth={1.75} aria-hidden />
      <span>{children}</span>
    </p>
  );
}
