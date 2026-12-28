"use client";

import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/button";
import { adminMessage } from "@/lib/admin/messages";
import { examsApi } from "@/lib/api/admin-exams";
import { ProblemError } from "@/lib/api/problem";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";

const words = strings.examBuilder;

/** «اعمل اختبار»: an empty draft, and the way into it. */
export function CreateExam({ series, named = false }: { series: { id: string; title: string }; /** One of several on the page. */ named?: boolean }) {
  const router = useRouter();
  const { busy, error, run } = useAction();
  return (
    <span className="inline-flex flex-wrap items-center gap-2.5">
      <Button
        type="button"
        size="sm"
        variant={named ? "secondary" : "primary"}
        className={named ? "border-input bg-card px-4 text-small font-medium" : "text-small"}
        aria-label={named ? words.createAria(series.title) : undefined}
        disabled={busy}
        onClick={() =>
          void run(async () => {
            try {
              await examsApi.create(series.id);
            } catch (failure) {
              // Another admin was faster: it is there.
              if (!(failure instanceof ProblemError) || failure.problem.code !== "EXAM_EXISTS") throw failure;
            }
            router.push(`/admin/exams/${series.id}`);
            router.refresh();
          })
        }
      >
        {words.create}
      </Button>
      {error ? (
        <span role="alert" className="text-small font-medium text-destructive">
          {adminMessage(error)}
        </span>
      ) : null}
    </span>
  );
}
