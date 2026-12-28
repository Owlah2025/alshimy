/**
 * Records an answer (spec 006, research R8), as a machine without a browser. Nobody has written down what an iPhone does
 * to a recording when a call comes in or the screen is locked. So no one event is trusted: whatever says that the sound
 * has stopped coming ends the recording and keeps what was said until then. Nothing is sent by itself.
 */

/** Ten minutes (BR-N8). The server forgives three seconds more. */
export const LONGEST_SECONDS = 600;
/** From here on the seconds that are left are shown. */
const WARN_SECONDS = 570;
/** A piece each second, so that an interruption costs one second. */
export const PIECE_MS = 1_000;
const SILENT_MS = 3_000;
const HIDDEN_MS = 1_000;
const LOOK_MS = 250;
/** How long the last piece is waited for. */
const LAST_PIECE_MS = 2_000;

export type Take = {
  file: File;
  /** As the clock had it. The server measures the file. */
  seconds: number;
  end: "pressed" | "limit" | "interrupted";
};

export type RecorderState =
  | { phase: "idle" }
  | { phase: "asking" }
  /** `awake`: the screen stays on by itself. */
  | { phase: "running"; seconds: number; awake: boolean }
  | { phase: "done"; take: Take }
  /** The person or the browser said no. */
  | { phase: "refused" }
  /** There is no microphone, or another program has it, or nothing came out of it. */
  | { phase: "missing" }
  /** This browser does not record. */
  | { phase: "cannot" };

export type Microphone = {
  /** Begins, and hands over a piece every `PIECE_MS`. `ended` comes after the last one. */
  record: (type: string, onPiece: (piece: Blob) => void, onEnded: () => void) => { stop: () => void };
  /** Tells that the sound stops coming: the track was muted or ended, or the recorder failed. */
  onTrouble: (run: () => void) => void;
  /** Lets go of it, and the browser takes its red sign away. */
  close: () => void;
};

/** What recording needs of a browser. */
export type RecorderWorld<M extends Microphone = Microphone> = {
  /** Whether there is a recorder and a microphone to ask for. A page without HTTPS has none. */
  able: () => boolean;
  /** Apple's engine, which every browser on an iPhone has. */
  apple: () => boolean;
  supports: (type: string) => boolean;
  open: () => Promise<M>;
  /** Null when the browser cannot keep the screen on. */
  keepAwake: () => Promise<(() => void) | null>;
  now: () => number;
  /** Runs again and again until the function it returns is called. */
  every: (ms: number, run: () => void) => () => void;
  onHidden: (run: (hidden: boolean) => void) => () => void;
};

/** Whether it is Apple's engine, which every browser on an iPhone has. Chrome names it too, and itself after it. */
export function isApple(userAgent: string): boolean {
  return userAgent.includes("AppleWebKit/") && !userAgent.includes("Chrome/");
}

/** The ending of a file by its type, as `FILE_KINDS.VOICE` has them. */
const endings: Record<string, string> = { "audio/webm": "webm", "audio/mp4": "m4a", "audio/ogg": "ogg" };

const plain = (type: string) => type.split(";", 1)[0].trim().toLowerCase();

/** The kind of file that this browser records best, or null when it records none that the server takes. */
export function kindFor({ apple, supports }: Pick<RecorderWorld, "apple" | "supports">): string | null {
  const best = apple() ? ["audio/mp4"] : ["audio/webm;codecs=opus"];
  return [...best, "audio/webm;codecs=opus", "audio/mp4", "audio/ogg;codecs=opus"].find(supports) ?? null;
}

/** The seconds that are left, once they are few. */
export function secondsLeft(seconds: number): number | null {
  return seconds >= WARN_SECONDS && seconds < LONGEST_SECONDS ? LONGEST_SECONDS - seconds : null;
}

export class Recorder<M extends Microphone = Microphone> {
  private state: RecorderState = { phase: "idle" };
  /** Lets go of everything of the recording that runs. */
  private run: { stop: () => void; drop: () => void } | null = null;

  constructor(
    private readonly world: RecorderWorld<M>,
    private readonly onState: (state: RecorderState, microphone: M | null) => void,
  ) {}

  private show(state: RecorderState, microphone: M | null = null) {
    this.state = state;
    this.onState(state, microphone);
  }

  /** It must run inside the press itself: a phone asks for the microphone only then. */
  start(): void {
    if (this.run) return;
    const type = this.world.able() ? kindFor(this.world) : null;
    if (type === null) return this.show({ phase: "cannot" });
    let dropped = false;
    const run = { stop: () => run.drop(), drop: () => void (dropped = true) };
    this.run = run;
    this.show({ phase: "asking" });
    this.world.open().then(
      (microphone) => (dropped ? microphone.close() : this.listen(microphone, type)),
      (error: unknown) => {
        if (dropped) return;
        this.run = null;
        const name = error instanceof Error ? error.name : "";
        this.show({ phase: name === "NotAllowedError" || name === "SecurityError" ? "refused" : "missing" });
      },
    );
  }

  /** «إيقاف»: what was said is kept. */
  stop(): void {
    this.run?.stop();
  }

  /** Throws away what runs, and forgets what was. */
  drop(): void {
    const run = this.run;
    this.run = null;
    run?.drop();
    if (this.state.phase !== "idle") this.show({ phase: "idle" });
  }

  private listen(microphone: M, type: string): void {
    const { world } = this;
    const pieces: Blob[] = [];
    const began = world.now();
    let heardAt = began;
    let hiddenAt: number | null = null;
    let awake = true;
    let ending: { how: Take["end"]; seconds: number; at: number } | null = null;
    let letSleep: (() => void) | null = null;
    let over = false;
    let recording: { stop: () => void };

    const running = () => this.show({ phase: "running", seconds: Math.floor((world.now() - began) / 1_000), awake }, microphone);
    const letGo = () => {
      over = true;
      stopLooking();
      stopWatching();
      letSleep?.();
      microphone.close();
    };
    const finish = () => {
      if (over) return;
      letGo();
      this.run = null;
      const { how, seconds } = ending ?? endOf("interrupted");
      const kind = plain(type);
      const file = new File(pieces, `recording.${endings[kind]}`, { type: kind });
      this.show(file.size === 0 ? { phase: "missing" } : { phase: "done", take: { file, seconds, end: how } });
    };
    /** A phone that slept tells of its sleep late, and then nothing was heard in between. */
    const endOf = (how: Take["end"]) => {
      const heard = how === "interrupted" && world.now() - heardAt > 2 * PIECE_MS ? heardAt : world.now();
      return { how, seconds: Math.min(LONGEST_SECONDS, Math.round((heard - began) / 1_000)), at: world.now() };
    };
    const end = (how: Take["end"]) => {
      if (over || ending) return;
      ending = endOf(how);
      recording.stop();
    };
    const look = () => {
      const now = world.now();
      if (ending) return now - ending.at > LAST_PIECE_MS ? finish() : undefined;
      if (now - heardAt > SILENT_MS || (hiddenAt !== null && now - hiddenAt > HIDDEN_MS)) return end("interrupted");
      if (now - began >= LONGEST_SECONDS * 1_000) return end("limit");
      if (this.state.phase !== "running" || this.state.seconds !== Math.floor((now - began) / 1_000)) running();
    };

    const stopLooking = world.every(LOOK_MS, look);
    const stopWatching = world.onHidden((hidden) => {
      // On a phone nothing runs while the page is hidden, so the coming back is looked at too.
      look();
      hiddenAt = hidden ? world.now() : null;
    });
    microphone.onTrouble(() => end("interrupted"));
    void world.keepAwake().then(
      (release) => {
        if (over) return release?.();
        letSleep = release;
        awake = release !== null;
        if (!ending) running();
      },
      () => {
        awake = false;
        if (!over && !ending) running();
      },
    );
    try {
      recording = microphone.record(
        type,
        (piece) => {
          if (piece.size === 0) return;
          heardAt = world.now();
          pieces.push(piece);
        },
        finish,
      );
    } catch {
      letGo();
      this.run = null;
      return this.show({ phase: "cannot" });
    }
    this.run = { stop: () => end("pressed"), drop: letGo };
    running();
  }
}
