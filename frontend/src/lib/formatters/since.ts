const units = [
  { seconds: 86_400, one: "يوم", two: "يومين", few: "أيام", many: "يوم" },
  { seconds: 3_600, one: "ساعة", two: "ساعتين", few: "ساعات", many: "ساعة" },
  { seconds: 60, one: "دقيقة", two: "دقيقتين", few: "دقايق", many: "دقيقة" },
  { seconds: 1, one: "ثانية", two: "ثانيتين", few: "ثواني", many: "ثانية" },
] as const;

/**
 * How long ago something happened, in the words of the admin pages: «دلوقتي», «من 40 ثانية»,
 * «من 12 دقيقة», «من ساعتين». Only for the browser: the server's answer would be old already.
 */
export function since(from: Date, now: Date): string {
  const passed = Math.floor((now.getTime() - from.getTime()) / 1000);
  if (passed < 10) return "دلوقتي";
  const unit = units.find((candidate) => passed >= candidate.seconds) ?? units[3];
  const count = Math.floor(passed / unit.seconds);
  if (count === 1) return `من ${unit.one}`;
  if (count === 2) return `من ${unit.two}`;
  return `من ${count} ${count <= 10 ? unit.few : unit.many}`;
}
