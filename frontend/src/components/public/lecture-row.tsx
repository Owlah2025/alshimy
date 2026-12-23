import { RecordingRow } from "@/components/public/recording-row";
import type { LectureRow as Lecture } from "@/lib/api/public-types";
import { formatLessonDate } from "@/lib/formatters/lesson-date";
import { mediaKind } from "@/lib/formatters/media-kind";
import { lectureHref } from "@/lib/public-links";

/** A standalone item in a list: «موعظة · 12 ديسمبر · فيديو وصوت» (Series artboard, second tab). */
export function LectureRow({ lecture, today }: { lecture: Lecture; today: string }) {
  const facts = [lecture.type.name, formatLessonDate(lecture.recorded_at, today), mediaKind(lecture)];
  return (
    <RecordingRow
      href={lectureHref(lecture.slug)}
      title={lecture.title}
      facts={facts.filter(Boolean).join(" · ")}
      seconds={lecture.duration_sec}
      className="px-3.5"
    />
  );
}
