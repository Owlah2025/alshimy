import { countOf } from "../formatters/count";

/** The attempts of one exam in the panel (`contracts/ui-routes.md` of spec 007, "Attempts"; D23). */
export const attemptList = {
  tabsAria: "أقسام الاختبار",
  tabs: { build: "الأسئلة والإعدادات", attempts: "المحاولات" },
  filterAria: "حالة المحاولات",
  filters: { all: "الكل", running: "شغالة", waiting: "مستنية", passed: "ناجح", failed: "لم ينجح" },
  caption: "محاولات الاختبار",
  columns: { student: "الطالب", number: "المحاولة", at: "بدأت", state: "النتيجة", message: "رسالة تليجرام" },
  number: (number: number, attempts: number) => `${number} من ${attempts}`,
  states: { running: "شغالة", waiting: "مستنية تصحيح", reopened: "بتتراجع", passed: "ناجح", failed: "لم ينجح" },
  points: (points: number, total: number, percent: number) => `${points} من ${total} (${percent}%)`,
  messages: { waiting: "في الطريق", sending: "في الطريق", sent: "وصلت", failed: "ما وصلتش", unclear: "مش متأكدين إنها وصلت", cancelled: "ما اتبعتتش" } as Record<string, string>,
  noMessage: "مفيش رسالة",
  count: (count: number) => countOf(count, "attempt"),
  pages: "صفحات المحاولات",
  empty: "لسه محدش دخل الاختبار",
  emptyBody: "أول محاولة هتظهر هنا.",
  emptyFilter: "مفيش محاولات بالحالة دي",
  file: "تنزيل CSV",
  fileHint: "الملف فيه أسماء الطلاب وإيميلاتهم ودرجاتهم، فمتبعتوش لحد.",
};
