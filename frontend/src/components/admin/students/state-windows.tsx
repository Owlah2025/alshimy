"use client";

import * as React from "react";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Field } from "@/components/ui/field";
import { Select } from "@/components/ui/select";
import { adminMessage } from "@/lib/admin/messages";
import { studentsApi, type StudentAccount, type SuspensionReason } from "@/lib/api/admin-students";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";
import { usePasswordAgain } from "./use-password-again";

const words = strings.students;
const reasons = Object.keys(words.stop.reasons) as SuspensionReason[];

/** Asks before an account is stopped or opened (FR-045). The reason is one of a list: nobody writes about a person here. */
export function StateWindows({
  student,
  open,
  onClose,
  onDone,
}: {
  student: StudentAccount;
  open: boolean;
  onClose: () => void;
  onDone: (student: StudentAccount) => void;
}) {
  const id = React.useId();
  const [reason, setReason] = React.useState<SuspensionReason | "">("");
  const { run, busy, error, setError } = useAction();
  const password = usePasswordAgain();
  const { reset } = password;
  React.useEffect(() => {
    if (open) return;
    setReason("");
    setError(null);
    reset();
  }, [open, reset, setError]);

  const stopping = student.state === "active";
  const window = stopping ? words.stop : words.open;
  const work = async () => {
    onDone(stopping && reason ? await studentsApi.suspend(student.id, student.version, reason) : await studentsApi.reinstate(student.id, student.version));
  };
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose();
      }}
      title={window.title(student.name)}
      body={window.body}
      confirmLabel={stopping ? words.suspend : words.reinstate}
      cancelLabel={strings.content.cancel}
      tone={stopping ? "destructive" : "default"}
      busy={busy}
      confirmDisabled={(stopping && reason === "") || password.missing}
      error={error ? adminMessage(error) : null}
      testID="student-window"
      onConfirm={() => void run(async () => void (await password.run(work)))}
    >
      {stopping ? (
        <Field compact label={words.stop.reason} htmlFor={id}>
          <Select id={id} controlSize="sm" value={reason} onChange={(event) => setReason(event.target.value as SuspensionReason)}>
            <option value="" disabled>
              {words.stop.choose}
            </option>
            {reasons.map((one) => (
              <option key={one} value={one}>
                {words.stop.reasons[one]}
              </option>
            ))}
          </Select>
        </Field>
      ) : null}
      {password.field}
    </ConfirmDialog>
  );
}
