import type { Metadata } from "next";
import { StudentPage } from "@/components/admin/students/student-page";
import { adminGet } from "@/lib/api/admin-server";
import type { StudentAccount } from "@/lib/api/admin-students";
import { strings } from "@/lib/strings";

/** Without the name: the title of a page goes into the history of the browser. */
export const metadata: Metadata = { title: strings.students.title };

/** `/admin/students/[id]`: one student (D25). */
export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const student = await adminGet<StudentAccount>(`/students/${encodeURIComponent((await params).id)}`);
  return <StudentPage key={student.id} initial={student} />;
}
