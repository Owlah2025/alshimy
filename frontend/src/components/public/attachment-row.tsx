import { FileText } from "lucide-react";
import type { Attachment } from "@/lib/api/public-types";
import { formatBytes } from "@/lib/formatters/size";

const TYPES: Record<string, string> = {
  "application/pdf": "PDF",
  "image/jpeg": "JPG",
  "image/png": "PNG",
  "image/webp": "WebP",
};

/** «PDF»: what kind of file it is. */
export function fileType(contentType: string): string {
  return TYPES[contentType] ?? contentType.split("/").pop()!.toUpperCase();
}

/** A file of a lesson, below 1024px (Lesson artboard). From 1024px it is one of the buttons under the title. */
export function AttachmentRow({ attachment }: { attachment: Attachment }) {
  return (
    <a
      href={attachment.url}
      className="flex items-center gap-2.5 rounded-[10px] border border-border bg-card p-3 hover:border-input focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
    >
      <span className="flex size-9 shrink-0 items-center justify-center rounded-md bg-badge-category text-badge-category-foreground">
        <FileText className="size-[18px]" strokeWidth={1.75} aria-hidden />
      </span>
      <span className="flex min-w-0 flex-1 flex-col">
        <span className="text-sm font-semibold">{attachment.title}</span>
        <span className="text-xs text-muted-foreground">
          {/* Alone in its direction, or the browser writes «PDF» after the number. */}
          <bdi>{fileType(attachment.content_type)}</bdi> · {formatBytes(attachment.size_bytes)}
        </span>
      </span>
    </a>
  );
}
