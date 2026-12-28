"use client";

import * as React from "react";
import { Mic } from "lucide-react";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/confirm-dialog";
import { adminMessage } from "@/lib/admin/messages";
import { questionsApi, type StoredAnswer } from "@/lib/api/admin-questions";
import { countOf } from "@/lib/formatters/count";
import { formatDuration } from "@/lib/formatters/size";
import { browserRecording, type BrowserMicrophone } from "@/lib/questions/microphone";
import { Recorder, secondsLeft, type RecorderState, type Take } from "@/lib/questions/recorder";
import { strings } from "@/lib/strings";
import { acceptOf, UploadError } from "@/lib/upload/upload";
import { useUpload, type UploadState } from "@/lib/upload/use-upload";
import { cn } from "@/lib/utils";
import { textButtonClass } from "../panel";
import { ProgressBar } from "../upload-field";
import { RecordingRow } from "./recording-row";

const words = strings.desk.recorder;

/**
 * What keeps an answer from being sent: a recording that is not «جاهز» yet, or one that the server did not take. The
 * answer would go out without it, and nobody would notice.
 */
export type VoicePending = "wait" | "broken" | null;

/** A recording that is here in the browser, spoken just now or chosen as a file. */
type Here = { number: number; file: File; seconds: number | null; end: Take["end"] | "chosen" };

/**
 * The recording of an answer (D14, FR-018, FR-019): it is spoken here or chosen, can be heard at once, and goes up
 * meanwhile. It belongs to the answer from «جاهز» on, and until then the one before it stays. `children` stands beside the
 * button.
 */
export function AnswerRecorder({
  questionID,
  voice,
  stored,
  error,
  onChange,
  onPending,
  children,
}: {
  questionID: string;
  voice: StoredAnswer["voice"];
  /** The recording that the server gives for this question. */
  stored: string | null;
  error?: string;
  onChange: (voice: StoredAnswer["voice"]) => void;
  onPending: (pending: VoicePending) => void;
  children?: React.ReactNode;
}) {
  const box = React.useRef<HTMLDivElement>(null);
  const input = React.useRef<HTMLInputElement>(null);
  const [here, setHere] = React.useState<Here | null>(null);
  const [asking, setAsking] = React.useState<"again" | "remove" | null>(null);

  const upload = useUpload("VOICE", (file) => onChange({ id: file.assetID, duration_sec: file.durationSec ?? 0 }));
  const { state: sending, start, reset } = upload;
  const keep = React.useCallback(
    (next: Omit<Here, "number">) => {
      setHere((last) => ({ ...next, number: (last?.number ?? 0) + 1 }));
      start(next.file);
    },
    [start],
  );

  const [{ state, microphone }, setRecording] = React.useState<{ state: RecorderState; microphone: BrowserMicrophone | null }>({
    state: { phase: "idle" },
    microphone: null,
  });
  const [recorder] = React.useState(
    () =>
      new Recorder<BrowserMicrophone>(browserRecording, (next, open) => {
        setRecording({ state: next, microphone: open });
        if (next.phase === "done") keep(next.take);
      }),
  );
  React.useEffect(() => () => recorder.drop(), [recorder]);

  // What was sent and is not the answer's any more was taken out of it from outside.
  const made = sending.phase === "ready" ? sending.file.assetID : null;
  const mine = here !== null && (made === null || made === voice?.id) ? here : null;
  const recording = state.phase === "asking" || state.phase === "running";
  const there = mine !== null || voice !== null;

  const failed = mine !== null && sending.phase === "failed" ? sending : null;
  const refused = failed !== null && !failed.canContinue;
  const waits = recording || (mine !== null && made === null && !refused);
  const pending = waits ? "wait" : failed ? "broken" : null;
  React.useEffect(() => {
    onPending(pending);
    return () => onPending(null);
  }, [pending, onPending]);

  // The button that was pressed is gone after most presses here.
  const view = recording ? "recording" : there ? "there" : "empty";
  const before = React.useRef(view);
  React.useEffect(() => {
    if (before.current === view) return;
    before.current = view;
    const active = document.activeElement;
    if (active && active !== document.body && !active.closest("[role=dialog], [role=alertdialog]")) return;
    box.current?.querySelector<HTMLElement>("[data-focus]")?.focus({ preventScroll: true });
  }, [view]);

  const hear = async (signal: AbortSignal): Promise<Blob> => {
    if (mine !== null && (made === null || made !== stored || canPlay(mine.file))) return mine.file;
    return questionsApi.recording(questionID, signal);
  };
  const again = () => (refused ? recorder.start() : setAsking("again"));
  const remove = () => {
    setAsking(null);
    setHere(null);
    reset();
    if (mine === null || made !== null) onChange(null);
  };

  const ask = asking === "remove" ? words.removeAsk : words.againAsk;
  const length = made === null && mine !== null ? mine.seconds : (voice?.duration_sec ?? null);
  return (
    <div ref={box} data-testid="recorder" data-view={view} className="flex flex-col gap-2">
      <div className="grid grid-cols-2 gap-2 empty:hidden">
        {view === "there" ? null : (
          <Button
            type="button"
            variant="secondary"
            data-focus
            aria-disabled={state.phase === "asking"}
            onClick={() => {
              if (state.phase === "running") recorder.stop();
              else recorder.start();
            }}
            className={cn(
              "h-[52px] rounded-[10px] border-input bg-card text-small",
              state.phase === "running" && "border-destructive bg-destructive/10 text-destructive hover:bg-destructive/15",
            )}
          >
            <Mic aria-hidden />
            {state.phase === "running" ? words.stop(formatDuration(state.seconds)) : words.record}
          </Button>
        )}
        {children}
      </div>

      {state.phase === "running" && microphone ? <Level microphone={microphone} /> : null}
      {state.phase === "running" && secondsLeft(state.seconds) !== null ? (
        <p role="timer" className="text-[13px] font-semibold text-destructive">
          {words.left(countOf(secondsLeft(state.seconds) ?? 0, "second"))}
        </p>
      ) : null}

      {!recording && there ? (
        <RecordingRow key={mine ? mine.number : (voice?.id ?? "")} duration={length} fetchFile={hear}>
          <button type="button" onClick={again} className={textButtonClass}>
            {words.again}
          </button>
          <button type="button" onClick={() => (refused ? remove() : setAsking("remove"))} className={cn(textButtonClass, "text-destructive")}>
            {words.remove}
          </button>
        </RecordingRow>
      ) : null}

      {!recording && mine ? <Sending state={sending} onContinue={() => void upload.retry()} /> : null}
      <div role="status" className="flex flex-col text-[13px] text-muted-foreground">
        {state.phase === "asking" ? <p>{words.asking}</p> : null}
        {state.phase === "running" && !state.awake ? <p>{words.keepOpen}</p> : null}
        {!recording && mine ? (
          <>
            {sending.phase === "processing" ? <p>{words.preparing}</p> : null}
            {made !== null ? <p className="font-semibold text-badge-completed-foreground">{words.ready}</p> : null}
            {mine.end === "limit" ? <p>{words.limit}</p> : null}
            {mine.end === "interrupted" ? <p>{words.interrupted(formatDuration(mine.seconds ?? 0))}</p> : null}
          </>
        ) : null}
      </div>
      <div role="alert" className="text-[13px] font-medium text-destructive empty:hidden">
        {state.phase === "refused" || state.phase === "missing" || state.phase === "cannot" ? words[state.phase] : error}
      </div>

      {view === "empty" ? (
        <button type="button" onClick={() => input.current?.click()} className={cn(textButtonClass, "-my-1 self-start")}>
          {words.choose}
        </button>
      ) : null}
      <input
        ref={input}
        type="file"
        accept={acceptOf("VOICE")}
        aria-label={words.choose}
        className="sr-only"
        tabIndex={-1}
        onChange={(event) => {
          const file = event.target.files?.[0];
          event.target.value = "";
          if (!file) return;
          recorder.drop();
          keep({ file, seconds: null, end: "chosen" });
        }}
      />

      <ConfirmDialog
        open={asking !== null}
        onOpenChange={(open) => (open ? undefined : setAsking(null))}
        title={ask.title}
        body={ask === words.removeAsk && made === null && voice !== null && mine !== null ? words.removeAsk.before : ask.body}
        confirmLabel={ask.confirm}
        cancelLabel={strings.content.cancel}
        onConfirm={() => {
          if (asking === "remove") return remove();
          setAsking(null);
          recorder.start();
        }}
        testID="ask-recording"
      />
    </div>
  );
}

/** A file that was chosen can be of a kind that this browser does not play. The one of the server plays everywhere. */
function canPlay(file: File): boolean {
  return file.type === "" || document.createElement("audio").canPlayType(file.type) !== "";
}

/** How far a recording has got on its way to the server. */
function Sending({ state, onContinue }: { state: UploadState; onContinue: () => void }) {
  if (state.phase === "uploading") {
    return (
      <div className="flex flex-col gap-1.5">
        <ProgressBar fraction={state.fraction} label={words.progressAria} />
        <p className="text-[13px] text-muted-foreground">{words.progress(Math.floor(state.fraction * 100))}</p>
      </div>
    );
  }
  if (state.phase !== "failed") return null;
  const cut = state.error instanceof UploadError && state.error.code === "INTERRUPTED";
  return (
    <div role="alert" className="flex flex-wrap items-center gap-x-2 text-[13px] text-destructive">
      <p>{cut ? words.stopped : adminMessage(state.error)}</p>
      {state.canContinue ? (
        <button type="button" onClick={onContinue} className={textButtonClass}>
          {words.continue}
        </button>
      ) : null}
    </div>
  );
}

/** How loud the microphone is. It is the only way to notice a muted one while speaking. */
function Level({ microphone }: { microphone: BrowserMicrophone }) {
  const bar = React.useRef<HTMLDivElement>(null);
  React.useEffect(() => {
    let frame = 0;
    const draw = () => {
      if (bar.current) bar.current.style.inlineSize = `${Math.round(microphone.level() * 100)}%`;
      frame = window.requestAnimationFrame(draw);
    };
    draw();
    return () => window.cancelAnimationFrame(frame);
  }, [microphone]);
  return (
    <div aria-hidden data-testid="level" className="h-1.5 overflow-hidden rounded-pill bg-border">
      <div ref={bar} className="h-full rounded-pill bg-destructive" />
    </div>
  );
}
