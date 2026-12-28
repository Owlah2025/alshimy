"use client";

import * as React from "react";
import { PaperView } from "@/components/exams/paper-view";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "@/components/ui/sheet";
import type { Exam } from "@/lib/api/admin-exams";
import { askedAs } from "@/lib/exams/preview";
import { strings } from "@/lib/strings";

const words = strings.attempt.preview;

/** «معاينة كطالب» (D22): the student's own page over the builder, filled from the draft. Nothing in it is sent or kept. */
export function ExamPreview({ exam, open, onClose }: { exam: Exam; open: boolean; onClose: () => void }) {
  // Radix leads back to its own trigger only, and this opens from the builder (as in `ConfirmDialog`).
  const opener = React.useRef<HTMLElement | null>(null);
  React.useEffect(() => {
    if (open) opener.current = document.activeElement as HTMLElement | null;
  }, [open]);
  return (
    <Sheet open={open} onOpenChange={(now) => (now ? undefined : onClose())}>
      <SheetContent
        side="bottom"
        closeLabel={words.close}
        className="overflow-y-auto pb-8 pt-4"
        data-testid="exam-preview"
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          opener.current?.focus();
        }}
      >
        <SheetTitle className="font-body text-base">{words.title}</SheetTitle>
        <SheetDescription className="mb-3 rounded-md bg-badge-ongoing px-3 py-2 text-badge-ongoing-foreground">{words.note}</SheetDescription>
        <Paper exam={exam} onClose={onClose} />
      </SheetContent>
    </Sheet>
  );
}

function Paper({ exam, onClose }: { exam: Exam; onClose: () => void }) {
  const [answers, setAnswers] = React.useState<Record<string, string>>({});
  return (
    <PaperView
      questions={askedAs(exam.questions, exam.settings.shuffle)}
      answers={answers}
      onAnswer={(id, value) => setAnswers((now) => ({ ...now, [id]: value }))}
      onSubmit={onClose}
    />
  );
}
