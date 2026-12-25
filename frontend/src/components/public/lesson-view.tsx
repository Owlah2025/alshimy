import { FileText } from "lucide-react";
import { DownloadLink } from "@/components/player/download-link";
import { MediaSwitch } from "@/components/player/media-switch";
import { AttachmentRow, fileType } from "@/components/public/attachment-row";
import { HeardButton } from "@/components/public/heard-button";
import { lessonAction } from "@/components/public/lesson-action";
import { ShareMenu } from "@/components/public/share-menu";
import type { PublicItem } from "@/lib/api/public-types";
import { lessonLength } from "@/lib/formatters/count";
import { formatFullDate } from "@/lib/formatters/lesson-date";
import { absoluteUrl } from "@/lib/public-links";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";

/**
 * A lesson or a standalone item: its recording, title, facts, actions, description and files (Lesson and
 * LessonDesktop artboards). `context` is the name before the facts from 1024px, where no header says it.
 */
export function LessonView({
  item,
  path,
  context,
  seriesID = null,
  mosqueName,
  children,
}: {
  item: PublicItem;
  path: string;
  context: string;
  seriesID?: string | null;
  mosqueName: string | null;
  children?: React.ReactNode;
}) {
  const facts = [formatFullDate(item.recorded_at), item.duration_sec === null ? null : lessonLength(item.duration_sec), mosqueName];
  return (
    <article>
      <MediaSwitch
        title={item.title}
        youtubeID={item.video?.source === "youtube" ? item.video.youtube_id : null}
        duration={item.duration_sec}
        audio={
          item.audio
            ? { id: item.id, url: item.audio.url, duration: item.duration_sec, title: item.title, subtitle: context, href: path, seriesID }
            : null
        }
      />
      <h1 className="mt-4 text-[26px] leading-[1.4] text-heading lg:mt-5 lg:text-[36px] lg:leading-[1.35]">{item.title}</h1>
      <p className="mt-1 text-sm text-muted-foreground lg:mt-1.5 lg:text-[15px]">
        <span className="hidden lg:inline">{context} · </span>
        {facts.filter(Boolean).join(" · ")}
      </p>

      <div className="mt-3.5 grid auto-cols-fr grid-flow-col gap-2 lg:mt-4 lg:flex lg:flex-wrap lg:gap-2.5">
        {item.audio ? <DownloadLink url={item.audio.url} /> : null}
        <ShareMenu title={item.title} url={absoluteUrl(path)} className={lessonAction}>
          {strings.public.lesson.share}
        </ShareMenu>
        <HeardButton id={item.id} seriesID={seriesID} duration={item.duration_sec} />
        {item.attachments.map((attachment) => (
          <a key={attachment.url} href={attachment.url} className={cn(lessonAction, "hidden lg:flex")}>
            <FileText strokeWidth={1.75} aria-hidden />
            {attachment.title} {fileType(attachment.content_type)}
          </a>
        ))}
      </div>

      {item.description ? (
        <p className="mt-4 max-w-[760px] whitespace-pre-line text-[15px] leading-[1.85] text-sh-ink-600 dark:text-muted-foreground lg:mt-[18px] lg:text-[17px] lg:leading-[1.9]">
          {item.description}
        </p>
      ) : null}
      {item.attachments.length > 0 ? (
        <div className="mt-3 flex flex-col gap-2 lg:hidden">
          {item.attachments.map((attachment) => (
            <AttachmentRow key={attachment.url} attachment={attachment} />
          ))}
        </div>
      ) : null}
      {children ? <div className="mt-4 lg:mt-6">{children}</div> : null}
    </article>
  );
}
