import { Download } from "lucide-react";
import { lessonAction } from "@/components/public/lesson-action";
import { strings } from "@/lib/strings";

/** «تحميل MP3». The file is on another domain, which names it and makes the browser save it (research R10). */
export function DownloadLink({ url }: { url: string }) {
  return (
    <a href={url} download className={lessonAction}>
      <Download strokeWidth={1.75} aria-hidden />
      {strings.public.lesson.download}
    </a>
  );
}
