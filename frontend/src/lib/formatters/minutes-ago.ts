import { countOf } from "./count";

/**
 * When a live stream began, in the site's formal Arabic: «بدأ الآن», «بدأ منذ دقيقتين», «بدأ منذ 14 دقيقة»,
 * «بدأ منذ ساعة». Whole hours after the first one. A clock that is behind says «بدأ الآن».
 */
export function startedAgo(startedAt: string, nowMS: number): string {
  const minutes = Math.floor((nowMS - Date.parse(startedAt)) / 60_000);
  if (!(minutes >= 1)) return "بدأ الآن";
  const [count, unit, one, two] = minutes < 60 ? ([minutes, "minute", "دقيقة", "دقيقتين"] as const) : ([Math.floor(minutes / 60), "hour", "ساعة", "ساعتين"] as const);
  return `بدأ منذ ${count === 1 ? one : count === 2 ? two : countOf(count, unit)}`;
}
