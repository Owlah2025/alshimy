/**
 * «من الدقيقة» as an admin writes it: «12:40», «1:02:03», or whole minutes as «12». The seconds; null for an empty field,
 * undefined for what is no time or lies behind the end of the lesson.
 */
export function minuteOf(text: string, length: number | null = null): number | null | undefined {
  const western = text.trim().replace(/[٠-٩]/g, (digit) => String(digit.charCodeAt(0) - 0x0660));
  if (western === "") return null;
  const parts = /^(?:(\d{1,2}):([0-5]\d):([0-5]\d)|(\d{1,3}):([0-5]\d)|(\d{1,3}))$/.exec(western);
  if (!parts) return undefined;
  const [hours, minutesOfHour, seconds, minutes, secondsOfMinute, whole] = parts.slice(1).map((part) => Number(part ?? 0));
  const at = hours * 3600 + (minutesOfHour + minutes + whole) * 60 + seconds + secondsOfMinute;
  return length !== null && at >= length ? undefined : at;
}
