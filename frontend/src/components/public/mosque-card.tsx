import { MapPin } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { Mosque } from "@/lib/api/public-types";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * Where the lessons are given (Schedule artboard; on `/about` too, D13). Each part shows only when an
 * admin has filled it, and without any the caller has no mosque to pass (FR-040).
 */
export function MosqueCard({ mosque: { name, address, map_url }, className }: { mosque: Mosque; className?: string }) {
  return (
    <div className={cn("flex items-center gap-3 rounded-lg border border-border bg-card p-3.5", className)} data-testid="mosque-card">
      <span className="flex size-12 shrink-0 items-center justify-center rounded-md bg-sh-navy-900 text-sh-gold-300">
        <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true" focusable="false">
          <path d="M2 21h20M4 21V9M3 9h2M4 9V6M8 21v-6a4 4 0 0 1 8 0v6M12 11V8M20 21V9M19 9h2M20 9V6" />
        </svg>
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        {name ? <span className="font-semibold text-heading">{name}</span> : null}
        {address ? <span className="text-caption text-muted-foreground">{address}</span> : null}
      </span>
      {map_url ? (
        <Button asChild variant="secondary" size="sm" className="gap-1.5 px-3 text-sm [&_svg]:size-4">
          <a href={map_url} target="_blank" rel="noopener noreferrer">
            <MapPin strokeWidth={1.75} aria-hidden />
            {strings.public.schedule.map}
          </a>
        </Button>
      ) : null}
    </div>
  );
}
