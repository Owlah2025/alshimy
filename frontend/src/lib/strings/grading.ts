import { countOf } from "../formatters/count";

const waiting = (count: number) => (count === 0 ? "مفيش محاولات مستنية" : count === 2 ? "محاولتين مستنيين" : `${countOf(count, "attempt")} مستنية`);

/** Grading essays in the panel (AdminGrading artboard; `contracts/ui-routes.md` of spec 007, "Panel: grading"). */
export const grading = {
  title: "تصحيح الأسئلة المقالية",
  waiting,
  subtitle: (count: number) => `${waiting(count)} · الطالب مش بيشوف نتيجته النهائية غير بعد الاعتماد.`,
  empty: "مفيش محاولات مستنية.",
  queue: "المحاولات",
  back: "كل المحاولات",
  pages: "صفحات المحاولات",
  tags: { waiting: "مستني", done: "اتصحح" },
  number: (number: number) => `محاولة ${number}`,
  numberOf: (number: number, attempts: number) => `محاولة ${number} من ${attempts}`,
  submitted: (ago: string) => `اتسلّمت ${ago}`,
  auto: (points: number, of: number) => `الاختياري ${points} من ${of}`,
  autoLabel: "الاختياري (تلقائي):",
  of: (points: number, of: number) => `${points} من ${of}`,

  sheet: "تصحيح المحاولة",
  worth: (points: number) => `من ${countOf(points, "point")}`,
  answer: "إجابة الطالب",
  noAnswer: "[الطالب ساب السؤال فاضي]",
  notes: "نقاط الإجابة النموذجية:",
  notesFor: "بتظهر للمصحح بس",
  points: "الدرجة",
  pointsRange: (most: number) => `من 0 لـ ${most}`,
  comment: "تعليق للطالب",
  commentHint: "بيظهر للطالب جنب درجته",
  states: { waiting: "بيتحفظ…", saved: "اتحفظ", failed: "لسه ما اتحفظش. بنجرّب تاني." },

  soFar: (points: number, total: number) => `المجموع: ${points} من ${total} لحد دلوقتي`,
  sum: (points: number, total: number, percent: number) => `المجموع: ${points} من ${total} (${percent}%)`,
  verdicts: { passed: "ناجح", failed: "لم ينجح" },
  willShow: (verdict: string) => `هيظهر للطالب: ${verdict}`,
  shows: (verdict: string) => `ظاهر للطالب: ${verdict}`,
  chooseAll: "اختار درجة لكل سؤال مقالي",
  release: "اعتماد النتيجة",
  signed: "اسمك بيتسجل مع التصحيح. لو اتعتمدت غلط، أي أدمن يقدر يرجعها للتصحيح من سجل المحاولة.",
  released: (name: string, points: number, total: number, verdict: string) =>
    `اتعتمدت نتيجة ${name}: ${points} من ${total} · ${verdict}. النتيجة ظهرت في حسابه.`,
  onTelegram: "هتوصله على تليجرام.",
  releasedBy: (admin: string, ago: string) => `${admin} اعتمد النتيجة دي ${ago}.`,
  /** Graded by the server alone, or by an admin whose account is gone. */
  someAdmin: "أدمن",
  old: "النسخة دي قديمة. حمّلناها من جديد.",
  own: "دي محاولتك إنت من قبل ما تبقى أدمن. أدمن تاني يصححها.",
  running: (until: string) => `الطالب لسه جوه الاختبار. المحاولة دي هتتسلّم الساعة ${until} على الأكتر، وبعدها تقدر تشوفها.`,

  reopen: {
    button: "رجّعها للتصحيح",
    title: "ترجّع المحاولة للتصحيح؟",
    body: "الطالب هيشوف إن نتيجته بتتراجع لحد ما تعتمدها تاني.",
    done: "المحاولة رجعت للتصحيح.",
  },
  remove: {
    button: "امسح المحاولة",
    title: "تمسح المحاولة دي؟",
    body: "إجابات الطالب ودرجته هيتمسحوا، والمحاولة مش هتتحسب عليه. مفيش رجوع.",
  },
  counted: {
    title: (points: number, of: number) => `إجاباته في الأسئلة الاختيارية (${points} من ${of})`,
    mine: (answer: string) => `إجابته: ${answer}`,
    right: (answer: string) => `الصحيح: ${answer}`,
    empty: "ساب السؤال فاضي",
  },
};
