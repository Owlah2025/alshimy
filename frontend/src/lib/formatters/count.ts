/**
 * A number with its noun, in the Arabic number groups: «درس واحد», «درسان», «3 دروس», «24 درسًا»,
 * «100 درس» (spec 003, research R14). Digits are Western (`DESIGN_SYSTEM.md` §1).
 */
const plural = new Intl.PluralRules("ar");

type Noun = {
  /** The whole phrase for 0, 1 and 2, which are written without a digit. */
  zero: string;
  one: string;
  two: string;
  /** The word after 3–10, after 11–99, and after 100, 101, 102 and the like. */
  few: string;
  many: string;
  other: string;
};

const nouns = {
  lesson: { zero: "لا دروس", one: "درس واحد", two: "درسان", few: "دروس", many: "درسًا", other: "درس" },
  series: { zero: "لا سلاسل", one: "سلسلة واحدة", two: "سلسلتان", few: "سلاسل", many: "سلسلة", other: "سلسلة" },
  hour: { zero: "أقل من ساعة", one: "ساعة واحدة", two: "ساعتان", few: "ساعات", many: "ساعة", other: "ساعة" },
  minute: { zero: "أقل من دقيقة", one: "دقيقة واحدة", two: "دقيقتان", few: "دقائق", many: "دقيقة", other: "دقيقة" },
  sermon: { zero: "لا مواعظ", one: "موعظة واحدة", two: "موعظتان", few: "مواعظ", many: "موعظة", other: "موعظة" },
  // The admin pages are written in the Egyptian dialect (AdminImport artboard: «استورد 24 درس», «2 فيديو»).
  adminLesson: { zero: "0 درس", one: "درس واحد", two: "درسين", few: "دروس", many: "درس", other: "درس" },
  video: { zero: "0 فيديو", one: "فيديو واحد", two: "2 فيديو", few: "فيديو", many: "فيديو", other: "فيديو" },
  // «اسأل الشيخ» speaks the dialect too: «الحد سؤالين في اليوم» (BR-Q3).
  question: { zero: "0 سؤال", one: "سؤال واحد", two: "سؤالين", few: "أسئلة", many: "سؤال", other: "سؤال" },
  // «باقي لك 4 محاولات»
  attempt: { zero: "0 محاولة", one: "محاولة واحدة", two: "محاولتين", few: "محاولات", many: "محاولة", other: "محاولة" },
  // The points of a question and of an exam: «درجة», «5 درجات» (AdminExam artboard).
  point: { zero: "0 درجة", one: "درجة", two: "درجتين", few: "درجات", many: "درجة", other: "درجة" },
  // The rules of an exam: «فيه 5 أسئلة اختيار وسؤالين مقاليين» (Exam artboard).
  choiceQuestion: { zero: "0 سؤال اختيار", one: "سؤال اختيار", two: "سؤالين اختيار", few: "أسئلة اختيار", many: "سؤال اختيار", other: "سؤال اختيار" },
  essayQuestion: { zero: "0 سؤال مقالي", one: "سؤال مقالي", two: "سؤالين مقاليين", few: "أسئلة مقالية", many: "سؤال مقالي", other: "سؤال مقالي" },
  student: { zero: "0 طالب", one: "طالب واحد", two: "طالبين", few: "طلاب", many: "طالب", other: "طالب" },
  // «3 ردود هتتبعت بكرة», on the board of the panel.
  adminAnswer: { zero: "0 رد", one: "رد واحد", two: "ردين", few: "ردود", many: "رد", other: "رد" },
  // The last seconds of a recording: «باقي 30 ثانية».
  second: { zero: "0 ثانية", one: "ثانية واحدة", two: "ثانيتين", few: "ثواني", many: "ثانية", other: "ثانية" },
  result: { zero: "لا نتائج", one: "نتيجة واحدة", two: "نتيجتان", few: "نتائج", many: "نتيجة", other: "نتيجة" },
} satisfies Record<string, Noun>;

export type CountedNoun = keyof typeof nouns;

export function countOf(count: number, noun: CountedNoun): string {
  const words: Noun = nouns[noun];
  if (count === 0) return words.zero;
  if (count === 1) return words.one;
  if (count === 2) return words.two;
  const group = plural.select(count);
  return `${count} ${group === "few" ? words.few : group === "many" ? words.many : words.other}`;
}

/** The length of one lesson: 2535 seconds → «42 دقيقة». */
export function lessonLength(seconds: number): string {
  return countOf(Math.round(seconds / 60), "minute");
}

/** The length of a lesson in a list: «38 د». */
export function shortLength(seconds: number): string {
  return `${Math.max(1, Math.round(seconds / 60))} د`;
}

/** The length of a video in the import table: «47 د», and from one hour «1:12 س» (AdminImport artboard). */
export function videoLength(seconds: number): string {
  const minutes = Math.max(1, Math.round(seconds / 60));
  if (minutes < 60) return `${minutes} د`;
  return `${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, "0")} س`;
}

/** The length of a whole series: «31 ساعة», or its minutes while it is under one hour. */
export function totalLength(seconds: number): string {
  return seconds < 3600 ? lessonLength(seconds) : countOf(Math.round(seconds / 3600), "hour");
}
