# Media test fixtures

`thumbnail.webp` is from 001. The others were added by spec 002 (T003) and hold no content:

- `silent-3s.mp3`, `silent-60s.mp3`: silent mono MP3s (ffmpeg `anullsrc`, libmp3lame 32 kbps,
  bit-exact flags, no metadata, no ID3 tag).
- `not-audio.mp3`: a one-second WAV renamed `.mp3`; the upload check must refuse it by content.
- `one-page.pdf`: a minimal valid one-page PDF (a grey rectangle, no text) with a correct
  cross-reference table, written by a short script.
- `cover.png`: a 600×600 PNG in the navy colour, for series covers.

`frontend/e2e/fixtures/` holds copies for the e2e suites.
