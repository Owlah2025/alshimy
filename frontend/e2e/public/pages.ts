/**
 * Every page of the public site, on the public data set: the one list that the specs of this folder
 * walk, so a new page is checked by all of them once it is added here. `pages.spec.ts` compares it with
 * the `page.tsx` files of `src/app/(public)` and fails when one is missing.
 */

/** Records the seeder stores with fixed names (`backend/cmd/e2e-seed/public_content_test.go`). */
export const NAWAWI = { id: "5e000000-0000-0000-0000-000000000002", slug: "شرح-الأربعين-النووية", title: "شرح الأربعين النووية", lessons: 42 };
export const TAWHID = { slug: "شرح-كتاب-التوحيد", title: "شرح كتاب التوحيد", lessons: 24 };
/** Changed and put back by visibility.spec.ts and exams.spec.ts; no other spec counts its lessons. */
export const SHUJA = { id: "5e000000-0000-0000-0000-000000000004", slug: "شرح-متن-أبي-شجاع", title: "شرح متن أبي شجاع", lessons: 36 };

/** A standalone item: a موعظة of رقائق with a video and a sound. */
export const QASWA = { slug: "قسوة-القلب-وعلاجها", title: "قسوة القلب وعلاجها" };
/** Changed and put back by lectures.spec.ts; no other spec counts the lectures. */
export const JAR = { id: "17e00000-0000-0000-0000-000000000005", slug: "خطبة-حقوق-الجار", title: "خطبة: حقوق الجار" };

/**
 * What every text of a seeded exam has (`backend/cmd/e2e-seed/exams_test.go`), and its ids. A visitor gets none of it; the rules of an
 * exam say «أسئلة اختيار», and the answers of «سؤال وجواب» begin with «سؤال تجريبي عن», so both are only found with a number.
 */
export const EXAM_TEXT = /سؤال تجريبي \d|اختيار \d|توضيح تجريبي|نقاط الإجابة|e7a000/;

export function lessonID(series: number, lesson: number): string {
  return `1e550000-0000-0000-${String(series).padStart(4, "0")}-${String(lesson).padStart(12, "0")}`;
}

/**
 * What a device keeps in its storage that heard two lessons of الأربعين النووية, and the third until 12:40, which its
 * player still holds.
 */
export const LISTENED: [key: string, value: string][] = [
  [
    "alshimy.listening.v1",
    JSON.stringify(
      Object.fromEntries(
        [
          { p: 2280, d: 2280, done: true },
          { p: 2700, d: 2700, done: true },
          { p: 760, d: 2535, done: false },
        ].map((listened, i) => [lessonID(2, i + 1), { ...listened, s: NAWAWI.id, at: i }]),
      ),
    ),
  ],
  ["alshimy.player.v1", JSON.stringify({ id: lessonID(2, 3) })],
];

/** What marks a record that no visitor may see: the start of its texts and address, and of its ids. */
export const SECRET_TEXT = "SECRET-";
export const SECRET_ID = "5ec2e7";

export type PublicPage = {
  /** The file under `src/app/(public)`. */
  file: string;
  path: string;
  /** The page's `<h1>`. */
  title: string;
};

/** A private link that is nobody's. `track.spec.ts` has real ones. */
export const UNKNOWN_TRACK = `/ask/track/${"A".repeat(43)}`;

/** Pages in the frame of the public site that only a student sees, with specs of their own (`e2e/me.spec.ts`, `exam-attempt.spec.ts`). */
export const STUDENT_PAGES = ["me/page.tsx", "me/attempts/[id]/page.tsx"];
/** The newest published question. Its answer has a text, a recording and a lesson. */
export const KAHF = { address: "3-سؤال-تجريبي-عن-فضل-سورة-الكهف", title: "سؤال تجريبي عن فضل سورة الكهف" };

/** Its record. The two before it are the other published questions of the seed. */
export const SEEDED_QUESTION_ID = "5ec2e70a-0000-0000-0000-000000000902";

/** What stands for the sheikh's words in every seeded answer. */
export const SEEDED_ANSWER = "[نص رد الشيخ]";

export const PUBLIC_PAGES: PublicPage[] = [
  { file: "page.tsx", path: "/", title: TAWHID.title },
  { file: "series/page.tsx", path: "/series", title: "المكتبة" },
  { file: "series/[slug]/page.tsx", path: `/series/${NAWAWI.slug}`, title: NAWAWI.title },
  { file: "series/[slug]/[number]/page.tsx", path: `/series/${NAWAWI.slug}/3`, title: "الحديث الثالث: بني الإسلام على خمس" },
  { file: "lectures/page.tsx", path: "/lectures", title: "المكتبة" },
  { file: "lectures/[slug]/page.tsx", path: `/lectures/${QASWA.slug}`, title: QASWA.title },
  { file: "category/[slug]/page.tsx", path: "/category/رقائق", title: "رقائق" },
  { file: "exams/page.tsx", path: "/exams", title: "الاختبارات" },
  { file: "exams/[slug]/page.tsx", path: `/exams/${NAWAWI.slug}`, title: NAWAWI.title },
  { file: "schedule/page.tsx", path: "/schedule", title: "جدول الدروس" },
  { file: "ask/page.tsx", path: "/ask", title: "اسأل الشيخ" },
  { file: "qa/page.tsx", path: "/qa", title: "سؤال وجواب" },
  { file: "qa/[address]/page.tsx", path: `/qa/${KAHF.address}`, title: KAHF.title },
  { file: "ask/track/[token]/page.tsx", path: UNKNOWN_TRACK, title: "متابعة السؤال" },
  { file: "about/page.tsx", path: "/about", title: "الشيخ أحمد بن علي الشيمي" },
  { file: "privacy/page.tsx", path: "/privacy", title: "الخصوصية" },
  { file: "search/page.tsx", path: "/search", title: "البحث" },
  { file: "not-allowed/page.tsx", path: "/not-allowed", title: "هذه الصفحة للأدمن فقط" },
];
