/**
 * What the phone's lock screen and a headset show and press (spec 003, FR-020; research R8). Browsers
 * know different parts of `navigator.mediaSession`, and one that does not know a part throws, so each part
 * is tried alone. Without it the sound plays all the same.
 */
type Session = Pick<MediaSession, "setActionHandler" | "setPositionState" | "metadata" | "playbackState">;

export type LockScreenControls = {
  play: () => void;
  pause: () => void;
  skip: (direction: 1 | -1) => void;
  seek: (position: number) => void;
};

export type LockScreenLesson = { title: string; series: string; sheikh: string };

export type LockScreenPlace = { running: boolean; position: number; duration: number | null; speed: number };

function attempt(part: () => void): void {
  try {
    part();
  } catch {
    // This browser does not know this part.
  }
}

/** Hands the presses to the player; the answer takes them back. */
export function listenToLockScreen(session: Session | undefined, controls: LockScreenControls): () => void {
  if (!session) return () => {};
  const handlers: [MediaSessionAction, MediaSessionActionHandler][] = [
    ["play", controls.play],
    ["pause", controls.pause],
    ["seekbackward", () => controls.skip(-1)],
    ["seekforward", () => controls.skip(1)],
    ["seekto", ({ seekTime }) => seekTime !== undefined && controls.seek(seekTime)],
  ];
  for (const [action, handler] of handlers) attempt(() => session.setActionHandler(action, handler));
  return () => {
    for (const [action] of handlers) attempt(() => session.setActionHandler(action, null));
  };
}

/** The lesson, its series and the sheikh's name, or nothing when the player holds no lesson. */
export function showLesson(
  session: Session | undefined,
  lesson: LockScreenLesson | null,
  describe: (words: MediaMetadataInit) => MediaMetadata = (words) => new MediaMetadata(words),
): void {
  if (!session) return;
  attempt(() => {
    session.metadata = lesson && describe({ title: lesson.title, album: lesson.series, artist: lesson.sheikh });
  });
}

/** Whether the lesson plays, and where; the lock screen counts on from there by itself. */
export function showPlace(session: Session | undefined, place: LockScreenPlace | null): void {
  if (!session) return;
  attempt(() => {
    session.playbackState = place === null ? "none" : place.running ? "playing" : "paused";
  });
  attempt(() => {
    if (place === null || place.duration === null) session.setPositionState();
    else session.setPositionState({ duration: place.duration, position: Math.min(place.position, place.duration), playbackRate: place.speed });
  });
}
