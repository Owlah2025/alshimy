import Link from "next/link";
import { strings } from "@/lib/strings";

const words = strings.examBuilder;

/** The way back from an exam: all exams, and its series. */
export function ExamCrumb({ series, children }: { series: { id: string; title: string }; children?: string }) {
  return (
    <>
      <Link href="/admin/exams" className="text-primary hover:underline">
        {words.title}
      </Link>{" "}
      ‹{" "}
      <Link href={`/admin/series/${series.id}`} className="text-primary hover:underline">
        {series.title}
      </Link>
      {children ? ` ‹ ${children}` : null}
    </>
  );
}
