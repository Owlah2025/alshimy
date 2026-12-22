/**
 * Every page of the public site, on the public data set: the one list that the specs of this folder
 * walk, so a new page is checked by all of them once it is added here. `pages.spec.ts` compares it with
 * the `page.tsx` files of `src/app/(public)` and fails when one is missing.
 */

/** Records the seeder stores with fixed names (`backend/cmd/e2e-seed/public_content_test.go`). */
export const NAWAWI = { slug: "شرح-الأربعين-النووية", title: "شرح الأربعين النووية", lessons: 42 };
export const TAWHID = { slug: "شرح-كتاب-التوحيد", title: "شرح كتاب التوحيد", lessons: 24 };
/** Changed and put back by visibility.spec.ts; no other spec counts its lessons. */
export const SHUJA = { id: "5e000000-0000-0000-0000-000000000004", slug: "شرح-متن-أبي-شجاع", title: "شرح متن أبي شجاع", lessons: 36 };

export function lessonID(series: number, lesson: number): string {
  return `1e550000-0000-0000-${String(series).padStart(4, "0")}-${String(lesson).padStart(12, "0")}`;
}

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

export const PUBLIC_PAGES: PublicPage[] = [
  { file: "page.tsx", path: "/", title: "الرئيسية" },
  { file: "series/page.tsx", path: "/series", title: "السلاسل العلمية" },
  { file: "series/[slug]/page.tsx", path: `/series/${NAWAWI.slug}`, title: NAWAWI.title },
  { file: "series/[slug]/[number]/page.tsx", path: `/series/${NAWAWI.slug}/3`, title: "الحديث الثالث: بني الإسلام على خمس" },
  { file: "lectures/page.tsx", path: "/lectures", title: "المحاضرات والمواعظ والخطب" },
  { file: "schedule/page.tsx", path: "/schedule", title: "جدول الدروس" },
  { file: "about/page.tsx", path: "/about", title: "عن الشيخ" },
  { file: "search/page.tsx", path: "/search", title: "البحث" },
  { file: "ask/page.tsx", path: "/ask", title: "اسأل الشيخ" },
  { file: "qa/page.tsx", path: "/qa", title: "سؤال وجواب" },
  { file: "exams/page.tsx", path: "/exams", title: "الاختبارات" },
  { file: "me/page.tsx", path: "/me", title: "حسابي" },
  { file: "not-allowed/page.tsx", path: "/not-allowed", title: "هذه الصفحة للأدمن فقط" },
];
