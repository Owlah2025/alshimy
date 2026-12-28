"use client";

import * as React from "react";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { countOf } from "@/lib/formatters/count";
import { strings } from "@/lib/strings";

const words = strings.examBuilder.windows;

export type Asking = "structure" | "wording" | "close" | "discard" | "remove";

/** What the builder asks before it publishes, hides, goes back or deletes (`contracts/ui-routes.md`, "Publishing"). */
export function ExamWindows({
  asking,
  running,
  busy,
  error,
  onClose,
  onPublish,
  onHide,
  onDiscard,
  onDelete,
}: {
  asking: Asking | null;
  /** How many students are inside now. */
  running: number;
  busy: boolean;
  error: string | null;
  onClose: () => void;
  onPublish: (as: "correction" | "version" | null) => void;
  onHide: () => void;
  onDiscard: () => void;
  onDelete: () => void;
}) {
  const id = React.useId();
  const [as, setAs] = React.useState<"correction" | "version" | null>(null);
  React.useEffect(() => {
    if (asking !== "wording") setAs(null);
  }, [asking]);
  const inside = running > 0 ? <p className="text-sm leading-6">{words.inside(countOf(running, "student"))}</p> : null;
  const window = (name: Asking) => ({
    open: asking === name,
    onOpenChange: (open: boolean) => {
      if (!open) onClose();
    },
    title: words[name].title,
    body: words[name].body,
    confirmLabel: words[name].confirm,
    cancelLabel: strings.content.cancel,
    busy,
  });

  return (
    <>
      <ConfirmDialog {...window("structure")} tone="default" onConfirm={() => onPublish("version")}>
        {inside}
      </ConfirmDialog>
      <ConfirmDialog {...window("wording")} tone="default" confirmDisabled={as === null} onConfirm={() => onPublish(as)}>
        <fieldset className="flex min-w-0 flex-col gap-1">
          <legend className="sr-only">{words.wording.body}</legend>
          {(["correction", "version"] as const).map((choice) => (
            <label key={choice} className="flex min-h-11 cursor-pointer items-center gap-2.5 text-small">
              <input type="radio" name={`${id}-as`} checked={as === choice} onChange={() => setAs(choice)} className="size-5 shrink-0 accent-primary" />
              {words.wording[choice]}
            </label>
          ))}
        </fieldset>
        {inside}
      </ConfirmDialog>
      <ConfirmDialog {...window("close")} onConfirm={onHide} />
      <ConfirmDialog {...window("discard")} onConfirm={onDiscard} />
      <ConfirmDialog {...window("remove")} error={error} onConfirm={onDelete} />
    </>
  );
}
