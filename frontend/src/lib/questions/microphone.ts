import { isApple, PIECE_MS, type Microphone, type RecorderWorld } from "./recorder";

/** Speech, one channel (research R8). */
const BITS_PER_SECOND = 64_000;
/** What counts as nothing in the picture of the loudness. */
const QUIET_DB = -60;

/** The microphone of this browser, and how loud it is right now. */
export class BrowserMicrophone implements Microphone {
  private readonly meter: AnalyserNode | null = null;
  private readonly samples = new Float32Array(new ArrayBuffer(2048 * 4));

  constructor(
    private readonly stream: MediaStream,
    private readonly context: AudioContext | null,
  ) {
    if (context === null) return;
    this.meter = context.createAnalyser();
    this.meter.fftSize = this.samples.length;
    context.createMediaStreamSource(stream).connect(this.meter);
  }

  record(type: string, onPiece: (piece: Blob) => void, onEnded: () => void) {
    const recorder = new MediaRecorder(this.stream, { mimeType: type, audioBitsPerSecond: BITS_PER_SECOND });
    recorder.addEventListener("dataavailable", (event) => onPiece(event.data));
    // After an error the browser stops it by itself.
    recorder.addEventListener("stop", onEnded);
    recorder.start(PIECE_MS);
    return {
      stop() {
        if (recorder.state !== "inactive") recorder.stop();
      },
    };
  }

  onTrouble(run: () => void) {
    for (const track of this.stream.getAudioTracks()) {
      track.addEventListener("mute", run);
      track.addEventListener("ended", run);
    }
  }

  close() {
    for (const track of this.stream.getTracks()) track.stop();
    void this.context?.close().catch(() => undefined);
  }

  /** From 0 to 1. */
  level(): number {
    if (this.meter === null) return 0;
    this.meter.getFloatTimeDomainData(this.samples);
    let loudest = 0;
    for (const sample of this.samples) loudest = Math.max(loudest, Math.abs(sample));
    return loudest === 0 ? 0 : Math.min(1, Math.max(0, 1 - (20 * Math.log10(loudest)) / QUIET_DB));
  }
}

function newContext(): AudioContext | null {
  try {
    return new AudioContext();
  } catch {
    return null;
  }
}

export const browserRecording: RecorderWorld<BrowserMicrophone> = {
  able: () => typeof MediaRecorder !== "undefined" && typeof navigator.mediaDevices?.getUserMedia === "function",
  apple: () => isApple(navigator.userAgent),
  supports: (type) => MediaRecorder.isTypeSupported(type),
  async open() {
    // Inside the press: an iPhone keeps one silent that is made later.
    const context = newContext();
    try {
      return new BrowserMicrophone(await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1 } }), context);
    } catch (error) {
      void context?.close().catch(() => undefined);
      throw error;
    }
  },
  async keepAwake() {
    if (!("wakeLock" in navigator)) return null;
    const lock = await navigator.wakeLock.request("screen");
    return () => void lock.release().catch(() => undefined);
  },
  // The other clock of the browser can stand still while a phone sleeps.
  now: () => Date.now(),
  every(ms, run) {
    const timer = window.setInterval(run, ms);
    return () => window.clearInterval(timer);
  },
  onHidden(run) {
    const tell = () => run(document.visibilityState === "hidden");
    document.addEventListener("visibilitychange", tell);
    return () => document.removeEventListener("visibilitychange", tell);
  },
};
