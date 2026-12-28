"use client";

import { useRouter } from "next/navigation";
import * as React from "react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { studentsApi, type StudentAccount } from "@/lib/api/admin-students";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";
import { usePasswordAgain } from "./use-password-again";

const words = strings.students.remove;

/** Deletes an account for a student who asks for it (US11; FR-045, FR-047). Then the list opens. */
export function DeleteStudent({ student: { id, version, name } }: { student: StudentAccount }) {
  const router = useRouter();
  const [asking, setAsking] = React.useState(false);
  const { run, busy, error, setError } = useAction();
  const password = usePasswordAgain();
  const show = (open: boolean) => {
    setError(null);
    password.reset();
    setAsking(open);
  };
  return (
    <>
      <Button type="button" variant="secondary" size="sm" className="text-small text-destructive" onClick={() => show(true)}>
        {words.button}
      </Button>
      <ConfirmDialog
        open={asking}
        onOpenChange={show}
        title={words.title(name)}
        body={words.body}
        confirmLabel={words.button}
        cancelLabel={strings.content.cancel}
        busy={busy}
        confirmDisabled={password.missing}
        error={error ? adminMessage(error) : null}
        testID="delete-student"
        onConfirm={() =>
          void run(async () => {
            const done = await password.run(async () => void (await studentsApi.remove(id, version)));
            if (!done) return;
            // The page of a deleted account is not found, so «رجوع» does not lead to it.
            router.replace("/admin/settings?tab=students");
            router.refresh();
          })
        }
      >
        {password.field}
      </ConfirmDialog>
    </>
  );
}
