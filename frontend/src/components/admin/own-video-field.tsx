"use client";

import * as React from "react";
import { HLSPlayer } from "@/components/media/hls-player";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { contentApi, type Item } from "@/lib/api/content";
import { formatDay } from "@/lib/formatters/date";
import { formatBytes, formatDuration } from "@/lib/formatters/size";
import { strings } from "@/lib/strings";
import { filmView, takesThePlace, wasEnded, type FilmView } from "@/lib/upload/film-view";
import { acceptOf } from "@/lib/upload/upload";
import { useFilmJobs, useUploads } from "@/lib/upload/upload-provider";
import { cn } from "@/lib/utils";
import { AroundFileName, FileName } from "./file-name";
import { textButtonClass } from "./panel";
import { ProgressBar } from "./upload-field";
import { useAction } from "./use-action";

const copy = strings.content.ownVideo;
const line = "mt-2 text-[13px] text-nav-muted";

/** The film of one lesson as this browser and the server know it. */
export function useFilmView(item: Item | null): FilmView {
  const jobs = useFilmJobs();
  return filmView(item, item ? (jobs.find((job) => job.itemID === item.id) ?? null) : null);
}

/**
 * «فيديو مرفوع» in the form of a lesson (spec 005, D7–D13, D20): choosing a film, and what became of
 * it. Everything here acts at once and belongs to the lesson, not to the form: nothing waits for
 * «حفظ الدرس», and nothing here makes the form unsaved. Only «شيل» under the film that the lesson shows
 * is a choice of the form, `onRemove`.
 */
export function OwnVideoField({ item, href, onRemove }: { item: Item | null; href: string; onRemove: () => void }) {
  if (!item) return <p className="rounded-[10px] bg-background p-3 text-[13px] text-nav-muted">{copy.saveFirst}</p>;
  return <FilmBox item={item} href={href} onRemove={onRemove} />;
}

function FilmBox({ item, href, onRemove }: { item: Item; href: string; onRemove: () => void }) {
  const { queue, changed } = useUploads();
  const jobs = useFilmJobs();
  const view = useFilmView(item);
  const input = React.useRef<HTMLInputElement>(null);
  const [asking, setAsking] = React.useState<"cancel" | "replace" | null>(null);
  const [over, setOver] = React.useState(false);
  const choosing = useAction();
  const removal = useAction();
  const retrial = useAction();
  const acceptance = useAction();
  const [playing, setPlaying] = React.useState<string | null>(null);

  const job = jobs.find((film) => film.itemID === item.id) ?? null;
  const upload = item.video_upload;
  const own = item.own_video;
  // A film on its way hides the one that is shown until then.
  const ready = view.kind === "none" ? own : null;
  const named = ready
    ? { name: ready.filename, size: ready.size_bytes }
    : view.overtaken || (upload && !job)
      ? upload && { name: upload.filename, size: upload.size_bytes }
      : job && { name: job.name, size: job.size };

  const pick = () => input.current?.click();
  const take = (file: File) =>
    void choosing.run(async () => {
      const goingOn = view.kind === "away" ? view.upload : null;
      if (goingOn && file.size !== goingOn.size_bytes) throw new OtherFile();
      const requestID = goingOn?.resume?.client_request_id;
      const goesOn = goingOn && requestID ? { requestID, assetID: goingOn.asset_id } : undefined;
      await queue.add({ itemID: item.id, href, file, goesOn });
    });

  const cancel = () =>
    void removal.run(async () => {
      await queue.pause(item.id);
      const film = view.overtaken ? upload?.asset_id : job ? job.assetID : upload?.asset_id;
      if (film) await contentApi.removeVideoUpload(item.id, film).finally(() => changed(item.id));
      await queue.drop(item.id);
      setAsking(null);
    });

  const button = (label: string, onClick: () => void, danger = false) => (
    <button key={label} type="button" onClick={onClick} className={cn(textButtonClass, danger && "text-destructive")}>
      {label}
    </button>
  );
  const chooseOther = button(copy.chooseOther, pick);
  // A film can be looked at before visitors see it (Q7).
  const film = ready ?? (view.kind === "no_sound" ? view.upload : null);
  const watched = film?.url && playing === film.asset_id ? film.url : null;
  const play = film && !watched ? button(copy.play, () => setPlaying(film.asset_id)) : null;
  const remove = (label: string) => button(label, () => setAsking("cancel"), true);

  const bar = (fraction: number, label: string) => (
    <div className="mt-2.5">
      <ProgressBar fraction={fraction} label={label} />
    </div>
  );

  const body = ((): { text: React.ReactNode; buttons: React.ReactNode } => {
    switch (view.kind) {
      case "none":
        if (!ready) return { text: null, buttons: null };
        return {
          text: (
            <>
              <p className="mt-2 text-[13px] text-badge-completed-foreground">
                {(ready.sound_url ? copy.ready : copy.readySilent)(formatDuration(ready.duration_sec))}
              </p>
              {ready.original_deleted_on ? (
                <p className={line}>{copy.originalGone(formatDay(ready.original_deleted_on))}</p>
              ) : ready.original_goes_on ? (
                <p className={line}>{copy.originalGoes(formatDay(ready.original_goes_on))}</p>
              ) : null}
            </>
          ),
          buttons: [play, button(copy.replace, () => setAsking("replace")), button(strings.content.remove, onRemove, true)],
        };
      case "queued": {
        const first = jobs.find((film) => film.status !== "sent" && film.status !== "failed" && film.itemID !== item.id);
        return {
          text: (
            <p className={line}>
              <AroundFileName text={copy.queued} name={first?.name ?? ""} />
            </p>
          ),
          buttons: remove(copy.cancel),
        };
      }
      case "sending":
        return {
          text: (
            <>
              {bar(view.fraction, copy.progressAria(job!.name))}
              <p className={line}>{copy.sending(Math.floor(view.fraction * 100))}</p>
              <p className={line}>{copy.keepOpen}</p>
            </>
          ),
          buttons: [button(copy.pause, () => void queue.pause(item.id)), remove(copy.cancel)],
        };
      case "stopped":
        return {
          text: (
            <>
              {bar(view.fraction, copy.progressAria(job!.name))}
              <p className={line}>{copy.stopped(Math.floor(view.fraction * 100))}</p>
              {job?.error ? (
                <p role="alert" className="mt-2 text-[13px] text-destructive">
                  {adminMessage(job.error)}
                </p>
              ) : null}
            </>
          ),
          buttons: [button(copy.goOn, () => queue.goOn(item.id)), remove(copy.cancel)],
        };
      case "away":
        return {
          text: (
            <p className={line}>
              <AroundFileName text={copy.away} name={view.upload.filename} /> {view.upload.resume ? copy.keptUntil(formatDay(view.upload.resume.expires_at)) : null}
            </p>
          ),
          buttons: [view.upload.resume ? button(copy.chooseSame, pick) : null, remove(copy.cancel)],
        };
      case "theirs":
        return {
          text: (
            <p className={line}>
              <AroundFileName text={copy.theirs} name={view.upload.filename} />
            </p>
          ),
          buttons: remove(strings.content.remove),
        };
      case "checking":
        return {
          text: (
            <p className={line}>
              {copy.checking} {copy.mayClose}
            </p>
          ),
          buttons: remove(strings.content.remove),
        };
      case "waiting":
        return { text: <p className={line}>{copy.waiting(view.before)}</p>, buttons: remove(strings.content.remove) };
      case "preparing":
        return {
          text: (
            <>
              {bar(view.percent / 100, copy.preparingAria(named?.name ?? ""))}
              <p className={line}>{copy.preparing(view.percent)}</p>
            </>
          ),
          buttons: remove(strings.content.remove),
        };
      case "no_sound":
        return {
          text: (
            <>
              <p className="mt-2 text-[13px] font-medium text-badge-ongoing-foreground">
                {copy.silent.title} {item.state === "published" ? copy.silent.shows[item.video_source] : copy.silent.hidden}
              </p>
              <p className={line}>{copy.silent.body}</p>
            </>
          ),
          buttons: [
            play,
            button(
              copy.accept,
              () => void acceptance.run(() => contentApi.acceptVideo(item.id, view.upload.asset_id).then(() => undefined).finally(() => changed(item.id))),
            ),
            chooseOther,
            remove(strings.content.remove),
          ],
        };
      case "failed":
        return {
          text: (
            <p className="mt-2 text-[13px] text-destructive">
              {copy.failed(copy.reasons[(view.upload.reason ?? "FAILED") as keyof typeof copy.reasons] ?? copy.reasons.FAILED)}
            </p>
          ),
          buttons: [
            view.upload.retryable
              ? button(
                  copy.retry,
                  () => void retrial.run(() => contentApi.retryVideo(view.upload.asset_id).then(() => undefined).finally(() => changed(item.id))),
                )
              : null,
            chooseOther,
            remove(strings.content.remove),
          ],
        };
      case "refused":
        return {
          text: (
            <p role="alert" className="mt-2 text-[13px] text-destructive">
              {adminMessage(view.error)}
            </p>
          ),
          buttons: [chooseOther, wasEnded(view.error) ? button(strings.content.remove, () => void queue.drop(item.id), true) : remove(strings.content.remove)],
        };
    }
  })();

  const empty = view.kind === "none" && !ready;
  const refusal = choosing.error ?? retrial.error ?? acceptance.error;
  const problem = refusal instanceof OtherFile ? copy.notTheSame : refusal ? adminMessage(refusal) : null;
  const status = copy.announce[ready ? "ready" : view.kind];

  return (
    <div role="group" aria-label={strings.content.lesson.ownVideo} className="flex flex-col gap-1.5" data-testid="own-video" data-state={ready ? "ready" : view.kind}>
      <input
        ref={input}
        type="file"
        accept={acceptOf("VIDEO")}
        aria-label={strings.content.lesson.ownVideo}
        className="sr-only"
        tabIndex={-1}
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = "";
          if (file) take(file);
        }}
      />
      {view.overtaken ? <p className="text-[13px] font-medium text-badge-ongoing-foreground">{copy.overtaken}</p> : null}
      <div
        className={cn("rounded-[10px] border border-dashed border-input bg-background p-3.5", over && "border-primary bg-accent")}
        onDragOver={(event) => {
          if (!empty) return;
          event.preventDefault();
          setOver(true);
        }}
        onDragLeave={() => setOver(false)}
        onDrop={(event) => {
          setOver(false);
          if (!empty) return;
          event.preventDefault();
          const file = event.dataTransfer.files[0];
          if (file) take(file);
        }}
      >
        {empty ? (
          <>
            <p className="text-[13px] leading-[1.7] text-nav-muted">{copy.empty}</p>
            <div className="-mb-2">{button(copy.choose, pick)}</div>
          </>
        ) : (
          <>
            {named ? (
              <div className="flex justify-between gap-2 text-small">
                <span className="min-w-0 font-semibold">
                  <FileName name={named.name} />
                </span>
                <span className="shrink-0 text-muted-foreground">{formatBytes(named.size)}</span>
              </div>
            ) : null}
            {watched ? (
              <div className="mt-2.5">
                <HLSPlayer url={watched} label={named?.name ?? ""} unavailableLabel={copy.notPlaying} />
              </div>
            ) : null}
            {body.text}
            <div className="-mb-2 flex flex-wrap gap-x-3">{body.buttons}</div>
          </>
        )}
      </div>
      {problem ? (
        <p role="alert" className="text-[13px] font-medium text-destructive">
          {problem}
        </p>
      ) : null}
      <Meanwhile item={item} view={view} />
      {/* Heard once at each change of state; the percentage stays silent. */}
      <p role="status" className="sr-only">
        {status}
      </p>
      <ConfirmDialog
        open={asking === "cancel"}
        onOpenChange={(open) => setAsking(open ? "cancel" : null)}
        title={copy.cancelTitle}
        body={copy.cancelBody}
        confirmLabel={copy.cancelConfirm}
        cancelLabel={strings.content.cancel}
        busy={removal.busy}
        error={removal.error ? adminMessage(removal.error) : null}
        onConfirm={cancel}
      />
      <ConfirmDialog
        open={asking === "replace"}
        onOpenChange={(open) => setAsking(open ? "replace" : null)}
        title={copy.replaceTitle}
        body={copy.replaceBody}
        confirmLabel={copy.choose}
        cancelLabel={strings.content.cancel}
        tone="default"
        onConfirm={() => {
          setAsking(null);
          pick();
        }}
      />
    </div>
  );
}

/** What visitors see until the film is ready (D13). */
function Meanwhile({ item, view }: { item: Item; view: FilmView }) {
  if (!takesThePlace(view)) return null;
  const nothing = item.video_source === "none" && !item.sound;
  const text = nothing
    ? copy.notYetPublishable
    : item.state === "published" && item.video_source !== "none"
      ? copy.visitorSees[item.video_source]
      : null;
  return text ? <p className="text-[13px] text-muted-foreground">{text}</p> : null;
}

/** Another file was chosen than the one that is half there. */
class OtherFile extends Error {}
