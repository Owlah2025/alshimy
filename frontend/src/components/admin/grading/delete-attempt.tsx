"use client";

import { useRouter } from "next/navigation";
import * as React from "react";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { gradingApi, type WholeAttempt } from "@/lib/api/admin-attempts";
import { attemptsHref } from "@/lib/exams/attempt-list";
import { strings } from "@/lib/strings";
import { cn } from "@/lib/utils";
import { textButtonClass } from "../panel";
import { useAction } from "../use-action";

const words = strings.grading.remove;

/** Deletes an attempt with its answers, and gives it back to the student (FR-045). Then the list of its exam opens. */
export function DeleteAttempt({ whole: { id, version, series } }: { whole: WholeAttempt }) {
  const router = useRouter();
  const [asking, setAsking] = React.useState(false);
  const { run, busy, error, setError } = useAction();
  return (
    <>
      <button
        type="button"
        className={cn(textButtonClass, "text-destructive")}
        onClick={() => {
          setError(null);
          setAsking(true);
        }}
      >
        {words.button}
      </button>
      <ConfirmDialog
        open={asking}
        onOpenChange={setAsking}
        title={words.title}
        body={words.body}
        confirmLabel={words.button}
        cancelLabel={strings.content.cancel}
        busy={busy}
        error={error ? adminMessage(error) : null}
        testID="delete-window"
        onConfirm={() =>
          void run(async () => {
            await gradingApi.remove(id, version);
            router.replace(series.id === null ? "/admin/grading" : attemptsHref(series.id));
            router.refresh();
          })
        }
      />
    </>
  );
}
