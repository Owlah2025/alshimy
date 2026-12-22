# Upload fixtures (spec 002, T003)

Copies of `backend/internal/media/testdata/` used by the admin e2e suites. They hold no content:
silence, a blank page and a flat colour.

| File | What it is | Made with |
|---|---|---|
| `silent-3s.mp3`, `silent-60s.mp3` | Silent mono MP3, 3 s and 60 s | `ffmpeg -f lavfi -i anullsrc=r=22050:cl=mono -t <s> -fflags +bitexact -flags:a +bitexact -map_metadata -1 -c:a libmp3lame -b:a 32k -id3v2_version 0` |
| `not-audio.mp3` | A WAV file renamed `.mp3`, refused by content | `ffmpeg -f lavfi -i anullsrc=r=8000:cl=mono -t 1 -c:a pcm_s16le -f wav` |
| `one-page.pdf` | A one-page PDF with a grey box, written byte by byte | see the backend testdata README |
| `cover.png` | A 600×600 PNG in the navy token colour | `ffmpeg -f lavfi -i color=c=0x13263D:s=600x600 -frames:v 1` |
