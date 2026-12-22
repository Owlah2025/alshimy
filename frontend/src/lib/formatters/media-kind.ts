import { strings } from "../strings";

const words = strings.public.lesson;

/** «فيديو وصوت», «فيديو» or «صوت فقط»; null when a lesson has neither. */
export function mediaKind(lesson: { has_video: boolean; has_audio: boolean }): string | null {
  if (lesson.has_video) return lesson.has_audio ? words.both : words.video;
  return lesson.has_audio ? words.audio : null;
}
