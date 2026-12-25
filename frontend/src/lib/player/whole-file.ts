type Source = {
  open: (element: HTMLAudioElement, track: unknown, position: () => number, onFailed: () => void) => Promise<void>;
  again: Source["open"];
  close: (element: HTMLAudioElement) => void;
};

/**
 * A sound without an address of its own, as a private recording: it is fetched whole and played from memory, because
 * Safari asks for a sound in pieces and the API gives this one as one (spec 006, contracts/ui-routes.md). The press on
 * play comes first and the file later; the element remembers the press, and it is the press that a phone asks for.
 */
export function wholeFile(fetchFile: (signal: AbortSignal) => Promise<Blob>): Source {
  let coming: AbortController | null = null;
  let address: string | null = null;

  const close = (element: HTMLAudioElement) => {
    coming?.abort();
    if (address === null) return;
    element.removeAttribute("src");
    element.load();
    URL.revokeObjectURL(address);
    address = null;
  };

  const open: Source["open"] = async (element, _track, position, onFailed) => {
    close(element);
    const run = new AbortController();
    coming = run;
    const file = await fetchFile(run.signal).catch(() => null);
    if (run.signal.aborted) return;
    if (file === null) {
      element.pause();
      onFailed();
      return;
    }
    const pressed = !element.paused;
    address = URL.createObjectURL(file);
    element.src = address;
    element.currentTime = position();
    // A browser that wants another press says it by this pause, and the button is there for it.
    if (pressed) await element.play().catch((error: unknown) => error instanceof DOMException && error.name === "NotAllowedError" && element.pause());
  };

  return { open, again: open, close };
}
