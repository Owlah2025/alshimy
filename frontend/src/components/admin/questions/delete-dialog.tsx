"use client";

import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { strings } from "@/lib/strings";
import { useAction } from "../use-action";

const words = strings.desk.removeAsk;

/** «امسح السؤال نهائيًا»: nothing brings it back, so the window says what goes (FR-038). */
export function DeleteDialog({ open, onOpenChange, onDelete }: { open: boolean; onOpenChange: (open: boolean) => void; onDelete: () => Promise<void> }) {
  const { busy, error, setError, run } = useAction();
  return (
    <ConfirmDialog
      open={open}
      onOpenChange={(next) => {
        if (busy) return;
        setError(null);
        onOpenChange(next);
      }}
      title={words.title}
      body={words.body}
      confirmLabel={words.confirm}
      cancelLabel={strings.content.cancel}
      busy={busy}
      onConfirm={() => void run(onDelete)}
      error={error ? adminMessage(error) : undefined}
      testID="delete-question"
    />
  );
}
