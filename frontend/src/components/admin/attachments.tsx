"use client";

import * as React from "react";
import { ArrowDown, ArrowUp, X } from "lucide-react";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { Input } from "@/components/ui/input";
import { adminMessage } from "@/lib/admin/messages";
import { contentApi, type Attachment, type Item } from "@/lib/api/content";
import { strings } from "@/lib/strings";
import { acceptOf } from "@/lib/upload/upload";
import { useUpload } from "@/lib/upload/use-upload";
import { Notice, type NoticeValue } from "./notice";
import { UploadStatus } from "./upload-field";
import { useAction } from "./use-action";

const copy = strings.content.lesson;
const iconButton =
  "inline-flex size-11 shrink-0 items-center justify-center rounded-md text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-40 [&_svg]:size-4";

/**
 * «مرفقات PDF» of a saved lesson or item: added as soon as the file is ready, titled after its file,
 * and renamed, ordered and removed in place. These are records of their own, so they are saved when
 * they change and not with the form.
 */
export function Attachments({
  item,
  onChanged,
  onBusy,
}: {
  item: Item;
  onChanged: (attachments: Attachment[]) => void;
  onBusy?: (busy: boolean) => void;
}) {
  const input = React.useRef<HTMLInputElement>(null);
  const action = useAction();
  const [removing, setRemoving] = React.useState<Attachment | null>(null);
  const upload = useUpload("DOCUMENT", (file, name) => {
    void action.run(async () => {
      const title = name.replace(/\.pdf$/i, "").trim() || name;
      onChanged((await contentApi.addAttachment(item.id, { asset_id: file.assetID, title })).attachments);
      upload.reset();
    });
  });

  const reportBusy = React.useRef(onBusy);
  React.useEffect(() => {
    reportBusy.current = onBusy;
  });
  React.useEffect(() => {
    reportBusy.current?.(upload.busy);
    return () => reportBusy.current?.(false);
  }, [upload.busy]);

  const list = item.attachments;
  const move = (index: number, by: number) => {
    const ids = list.map((attachment) => attachment.id);
    [ids[index], ids[index + by]] = [ids[index + by], ids[index]];
    void action.run(async () => onChanged((await contentApi.orderAttachments(item.id, ids)).attachments));
  };
  const notice: NoticeValue = action.error && !removing ? { error: action.error } : null;

  return (
    <div role="group" aria-label={copy.attachments} className="flex flex-col gap-1.5" data-testid="attachments">
      <span className="text-[13px] font-semibold text-nav-muted">{copy.attachments}</span>
      {list.length > 0 ? (
        <ol className="flex flex-col gap-1.5">
          {list.map((attachment, index) => (
            <li key={attachment.id} className="flex items-center gap-0.5 rounded-md border border-border ps-1.5">
              <Input
                // A new version arrives with a new title, and the field starts from it.
                key={attachment.version}
                controlSize="sm"
                aria-label={`${copy.attachmentTitle} ${index + 1}`}
                defaultValue={attachment.title}
                className="border-transparent px-1.5"
                onKeyDown={(event) => {
                  if (event.key !== "Enter") return;
                  event.preventDefault();
                  event.currentTarget.blur();
                }}
                onBlur={(event) => {
                  const title = event.target.value.trim();
                  if (title === attachment.title) return;
                  if (!title) {
                    event.target.value = attachment.title;
                    return;
                  }
                  void action.run(async () =>
                    onChanged((await contentApi.renameAttachment(attachment, title)).attachments),
                  );
                }}
              />
              <button type="button" className={iconButton} disabled={index === 0 || action.busy} aria-label={copy.moveUp(attachment.title)} onClick={() => move(index, -1)}>
                <ArrowUp aria-hidden />
              </button>
              <button type="button" className={iconButton} disabled={index === list.length - 1 || action.busy} aria-label={copy.moveDown(attachment.title)} onClick={() => move(index, 1)}>
                <ArrowDown aria-hidden />
              </button>
              <button type="button" className={`${iconButton} text-destructive`} disabled={action.busy} aria-label={copy.removeAttachment(attachment.title)} onClick={() => setRemoving(attachment)}>
                <X aria-hidden />
              </button>
            </li>
          ))}
        </ol>
      ) : null}
      <input
        ref={input}
        type="file"
        accept={acceptOf("DOCUMENT")}
        aria-label={copy.addPDF}
        tabIndex={-1}
        className="sr-only"
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = "";
          if (file) upload.start(file);
        }}
      />
      {upload.state.phase !== "idle" ? (
        <UploadStatus state={upload.state} onRetry={() => void upload.retry()} onCancel={upload.reset} />
      ) : (
        <button
          type="button"
          onClick={() => input.current?.click()}
          className="min-h-11 rounded-md border border-dashed border-input bg-card px-3 text-[13px] text-primary hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          {copy.addPDF}
        </button>
      )}
      <Notice value={notice} />
      <ConfirmDialog
        open={removing !== null}
        onOpenChange={(open) => {
          if (!open) setRemoving(null);
        }}
        title={copy.removeAttachmentTitle}
        body={copy.removeAttachmentBody(removing?.title ?? "")}
        confirmLabel={strings.content.remove}
        cancelLabel={strings.content.cancel}
        busy={action.busy}
        error={removing && action.error ? adminMessage(action.error) : null}
        onConfirm={() =>
          void action.run(async () => {
            if (!removing) return;
            await contentApi.removeAttachment(removing);
            onChanged(list.filter((attachment) => attachment.id !== removing.id));
            setRemoving(null);
          })
        }
      />
    </div>
  );
}
