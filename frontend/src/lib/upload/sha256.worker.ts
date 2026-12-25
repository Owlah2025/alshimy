import { sha256OfBlob } from "./sha256";

/**
 * The digest of a film in a thread of its own. Over 4 GB it takes more than a minute of work, and on
 * the page's own thread every key and press would wait for it. `upload-provider.tsx` starts it.
 */
self.onmessage = (event: MessageEvent<Blob>) => {
  sha256OfBlob(event.data).then(
    (sha256) => self.postMessage({ sha256 }),
    () => self.postMessage({ failed: true }),
  );
};
