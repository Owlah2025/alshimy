//go:build integration

package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestRealFilms prepares one film for each line of contracts/media-pipeline.md
// that a camera, a telephone or a cutting program can bring about.
func TestRealFilms(t *testing.T) {
	hdr := func(transfer string) []string {
		named, named265 := []string{}, ""
		if transfer != "" {
			named, named265 = []string{"-color_trc", transfer}, ":transfer="+transfer
		}
		return arguments(drawn(figures), drawn(tone), []string{
			"-t", "3", "-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le", "-tag:v", "hvc1",
			"-color_primaries", "bt2020", "-colorspace", "bt2020nc",
			"-x265-params", "log-level=error:colorprim=bt2020:colormatrix=bt2020nc" + named265,
		}, named, []string{"-c:a", "aac"})
	}
	film := func(name string, args ...[]string) func(*testing.T) string {
		return func(t *testing.T) string { return drawFilm(t, name, arguments(args...)...) }
	}
	const large = "1280x720 854x480"
	for name, tc := range map[string]struct {
		draw   func(*testing.T) string
		levels string
		length float64
		silent bool
		rate   string
	}{
		"1080p": {draw: func(t *testing.T) string { return plainFilm(t, figures, 13) }, levels: large, length: 13},
		"600 lines": {draw: func(t *testing.T) string { return plainFilm(t, "testsrc2=size=1066x600:rate=25", 3) },
			levels: "852x480", length: 3, rate: "25/1"},
		"360 lines": {draw: func(t *testing.T) string { return plainFilm(t, "testsrc2=size=640x360:rate=30", 3) },
			levels: "640x360", length: 3},
		"60 pictures a second": {draw: func(t *testing.T) string { return plainFilm(t, "testsrc2=size=1280x720:rate=60", 3) },
			levels: large, length: 3},
		"held upright": {draw: func(t *testing.T) string {
			return drawFilm(t, "upright.mov", "-display_rotation", "90", "-i", plainFilm(t, figures, 3), "-c", "copy")
		}, levels: "406x720 270x480", length: 3},
		"4K, held upright": {draw: func(t *testing.T) string {
			return drawFilm(t, "upright.mov", "-display_rotation", "-90", "-i", plainFilm(t, "testsrc2=size=3840x2160:rate=30", 2), "-c", "copy")
		}, levels: "406x720 270x480", length: 2},
		"HDR of an iPhone":       {draw: film("hdr.mov", hdr("arib-std-b67")), levels: large, length: 3},
		"HDR that names no kind": {draw: film("hdr.mov", hdr("")), levels: large, length: 3},
		"without a sound":        {draw: film("silent.mp4", drawn(figures), []string{"-t", "3"}, h264), levels: large, length: 3, silent: true},
		"one second and a half":  {draw: func(t *testing.T) string { return plainFilm(t, small, 1.5) }, levels: "320x180", length: 1.5, rate: "10/1"},
		"in fragments": {draw: func(t *testing.T) string {
			return plainFilm(t, small, 5, "-movflags", "frag_keyframe+empty_moov+default_base_moof")
		}, levels: "320x180", length: 5, rate: "10/1"},
		"ProRes and unpacked sound": {draw: film("prores.mov", drawn(figures), drawn(tone), []string{"-t", "2", "-c:v", "prores_ks", "-profile:v", "0", "-c:a", "pcm_s16le"}), levels: large, length: 2},
		"an unreadable sound first": {draw: film("two.mp4", drawn(small), drawn(tone), []string{"-t", "3", "-map", "0", "-map", "1", "-map", "1"}, h264,
			[]string{"-c:a:0", "libopus", "-c:a:1", "aac"}), levels: "320x180", length: 3, rate: "10/1"},
		"a cover, chapters and subtitles": {draw: func(t *testing.T) string {
			directory := t.TempDir()
			for file, text := range map[string]string{
				"words.srt": "1\n00:00:00,500 --> 00:00:01,500\nدرس تجريبي\n",
				"marks.txt": ";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=1500\ntitle=one\n",
			} {
				if err := os.WriteFile(filepath.Join(directory, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			cover := drawFilm(t, "cover.png", arguments(drawn("color=red:size=64x64"), []string{"-frames:v", "1"})...)
			return drawFilm(t, "full.mp4", "-i", plainFilm(t, small, 3), "-i", filepath.Join(directory, "words.srt"), "-i", cover,
				"-i", filepath.Join(directory, "marks.txt"), "-map", "0", "-map", "1", "-map", "2", "-map_chapters", "3",
				"-c", "copy", "-c:s", "mov_text", "-disposition:v:1", "attached_pic")
		}, levels: "320x180", length: 3, rate: "10/1"},
		// The next key picture comes after 7 seconds, the sound at once.
		"cut without encoding": {draw: func(t *testing.T) string {
			whole := plainFilm(t, small, 60, "-g", "80", "-keyint_min", "80", "-sc_threshold", "0")
			return drawFilm(t, "cut.mov", "-ss", "9", "-i", whole, "-c", "copy")
		}, levels: "320x180", length: 51, rate: "10/1"},
		"everything begins at 5 seconds": {draw: func(t *testing.T) string { return plainFilm(t, small, 3, "-output_ts_offset", "5") },
			levels: "320x180", length: 3, rate: "10/1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			studio := newStudio(t)
			result, err := studio.prepare(fileBytes(t, tc.draw(t)))
			if err != nil {
				t.Fatal(err)
			}
			if tc.rate == "" {
				tc.rate = "30/1"
			}
			directory := studio.published(t, result)
			var sizes []string
			for _, level := range result.Renditions {
				sizes = append(sizes, fmt.Sprintf("%dx%d", level.Width, level.Height))
				list := filepath.Join(directory, level.Name, levelList)
				look := asked(t, "-select_streams", "v", "-show_entries", "stream=codec_name,profile,width,height,pix_fmt,color_transfer,avg_frame_rate",
					"-of", "default=noprint_wrappers=1", list)
				described := strings.Join(look, " ")
				for _, want := range []string{"codec_name=h264", "profile=Main", "pix_fmt=yuv420p", "avg_frame_rate=" + tc.rate,
					fmt.Sprintf("width=%d", level.Width), fmt.Sprintf("height=%d", level.Height)} {
					if !strings.Contains(described+" ", want+" ") {
						t.Errorf("%s is %s, want %s", level.Name, described, want)
					}
				}
				if strings.Contains(described, "arib-std-b67") || strings.Contains(described, "smpte2084") {
					t.Errorf("%s still has the colours of HDR: %s", level.Name, described)
				}
				first := -1.0
				for _, at := range asked(t, "-select_streams", "v", "-skip_frame", "nokey", "-show_entries", "frame=pts_time", list) {
					second, _ := strconv.ParseFloat(strings.Trim(at, ","), 64)
					if first < 0 {
						first = second
					}
					if off := math.Abs(math.Remainder(second-first, 2)); off > 0.11 {
						t.Errorf("%s has key pictures at %.2f and %.2f seconds", level.Name, first, second)
						break
					}
				}
				sound := asked(t, "-select_streams", "a", "-show_entries", "stream=codec_name,sample_rate,channels", list)
				if tc.silent != (len(sound) == 0) || (!tc.silent && sound[0] != "aac,48000,1") {
					t.Errorf("the sound of %s is %q", level.Name, sound)
				}
			}
			if got := strings.Join(sizes, " "); got != tc.levels {
				t.Errorf("the levels are %s, want %s", got, tc.levels)
			}
			want := time.Duration(tc.length * float64(time.Second))
			if got := time.Duration(result.TrustedDurationMS) * time.Millisecond; !sameLength(got, want) {
				t.Errorf("the film lasts %s, want %s", got, want)
			}
			sound := filepath.Join(directory, soundFile)
			if tc.silent {
				if _, err := os.Stat(sound); !errors.Is(err, os.ErrNotExist) || result.SoundKey != "" {
					t.Errorf("a film without a sound got the file %q", result.SoundKey)
				}
				return
			}
			if got := strings.Join(asked(t, "-show_entries", "stream=codec_name,sample_rate,channels,bit_rate", sound), " "); got != "mp3,48000,1,64000" {
				t.Errorf("the sound file is %s", got)
			}
			if got := seconds(asked(t, "-show_entries", "format=duration", sound)[0]); !sameLength(got, want) {
				t.Errorf("the sound file lasts %s, want %s", got, want)
			}
		})
	}
}

// «صوت فقط» goes on where the picture stopped, so both count from the same
// second 0, also when a film is silent at first.
func TestTheSoundFileIsInStepWithThePicture(t *testing.T) {
	studio := newStudio(t)
	result, err := studio.prepare(fileBytes(t, drawFilm(t, "late.mp4", arguments(
		drawn(small), []string{"-itsoffset", "3"}, drawn(tone), []string{"-t", "8"}, h264, []string{"-c:a", "aac"})...)))
	if err != nil {
		t.Fatal(err)
	}
	const rate = 8000
	raw, err := exec.Command("ffmpeg", "-v", "error", "-i", filepath.Join(studio.published(t, result), soundFile),
		"-f", "s16le", "-ac", "1", "-ar", strconv.Itoa(rate), "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	for at := 0; at+1 < len(raw); at += 2 {
		if math.Abs(float64(int16(binary.LittleEndian.Uint16(raw[at:])))) > 1000 {
			if second := float64(at/2) / rate; math.Abs(second-3) > 0.1 {
				t.Errorf("the tone begins after %.2f seconds, want 3", second)
			}
			return
		}
	}
	t.Error("the sound file is silent")
}

// A visitor who goes to a place gets the piece of that place. When its sound
// lies in another piece, a film that is paused waits for it for ever, and one
// that plays is silent. A lesson can be a page of text or one drawing under a
// voice, and then no new picture comes for a long time.
func TestEachPieceHoldsTheSoundOfItsPicture(t *testing.T) {
	const thirty = "testsrc2=size=1280x720:rate=30"
	for name, tc := range map[string]struct{ picture, drawn string }{
		"one picture a second":            {"testsrc2=size=1280x720:rate=1", "null"},
		"30 pictures a second":            {thirty, "null"},
		"a minute without a new picture":  {thirty, `select='lt(t\,10)+gt(t\,70)'`},
		"a new picture every 8 seconds":   {"testsrc2=size=1280x720:rate=1/8", "null"},
		"one picture for the whole of it": {"testsrc2=size=1280x720:rate=1/90", "null"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			studio := newStudio(t)
			result, err := studio.prepare(fileBytes(t, plainFilm(t, tc.picture, 90, "-g", "5", "-vf", tc.drawn, "-fps_mode", "vfr")))
			if err != nil {
				t.Fatal(err)
			}
			wantPiecesInStep(t, studio.published(t, result), result, 15)
		})
	}
}

// wantPiecesInStep looks into each piece of each level.
func wantPiecesInStep(t *testing.T, directory string, result TranscodeResult, count int) {
	t.Helper()
	for _, level := range result.Renditions {
		pieces, err := filepath.Glob(filepath.Join(directory, level.Name, "s*.ts"))
		if err != nil || len(pieces) != count {
			t.Fatalf("%s has %d pieces, want %d (%v)", level.Name, len(pieces), count, err)
		}
		for _, piece := range pieces {
			first := func(stream string) float64 {
				at := math.Inf(1)
				for _, packet := range asked(t, "-select_streams", stream, "-show_entries", "packet=pts_time", piece) {
					second, err := strconv.ParseFloat(strings.Trim(packet, ","), 64)
					if err != nil {
						t.Fatalf("%s: %v", filepath.Base(piece), err)
					}
					at = min(at, second)
				}
				return at
			}
			if picture, sound := first("v"), first("a"); !(math.Abs(picture-sound) < 0.5) {
				t.Errorf("%s/%s: the picture begins at %.1f, the sound at %.1f", level.Name, filepath.Base(piece), picture, sound)
			}
		}
	}
}

// Some programs write the last page of a lesson without its length, and a voice
// over one drawing can come with a picture of a thirtieth of a second. The last
// picture stays until the voice ends, or the end of the film would be one piece
// of many minutes that nobody can go into. The other way round the film is silent
// to its end, and says so in each piece: a level that waits for a sound that never
// comes stays in memory whole. The sound file has the sound and nothing else.
func TestTheLastPictureStaysAndASoundThatEndsEarlyIsSilence(t *testing.T) {
	const length = 40
	for name, tc := range map[string]struct {
		picture        string
		pictureSeconds string
		soundSeconds   string
		sound          time.Duration
	}{
		"the picture ends after 10 seconds":        {"testsrc2=size=1280x720:rate=30", "10", "40", 40 * time.Second},
		"one picture of a thirtieth of a second":   {"testsrc2=size=1280x720:rate=30", "0.03", "40", 40 * time.Second},
		"one picture of a second, in a small film": {"testsrc2=size=640x360:rate=1", "1", "40", 40 * time.Second},
		"one picture of half a minute":             {"testsrc2=size=1280x720:rate=1/30", "30", "40", 40 * time.Second},
		"the sound ends after 5 seconds":           {"testsrc2=size=1280x720:rate=30", "40", "5", 5 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			studio := newStudio(t)
			result, err := studio.prepare(fileBytes(t, drawFilm(t, "film.mp4", arguments(
				[]string{"-t", tc.pictureSeconds}, drawn(tc.picture), []string{"-t", tc.soundSeconds}, drawn(tone), h264, []string{"-c:a", "aac"})...)))
			if err != nil {
				t.Fatal(err)
			}
			directory := studio.published(t, result)
			wantPiecesInStep(t, directory, result, (length+pieceSeconds-1)/pieceSeconds)
			if got := time.Duration(result.TrustedDurationMS) * time.Millisecond; !sameLength(got, length*time.Second) {
				t.Errorf("the film lasts %s, want %d seconds", got, length)
			}
			if got := seconds(asked(t, "-show_entries", "format=duration", filepath.Join(directory, soundFile))[0]); !sameLength(got, tc.sound) {
				t.Errorf("the sound file lasts %s, want %s", got, tc.sound)
			}
		})
	}
}

// Whatever a telephone wrote into the film stays in the original.
func TestNothingAboutTheOriginalBecomesPublic(t *testing.T) {
	marks := []string{"+30.0444+031.2357/", "Made Up Phone 9", "secret title", "درس تجريبي قبل النشر", "somebody"}
	studio := newStudio(t)
	original := fileBytes(t, plainFilm(t, small, 3, "-movflags", "use_metadata_tags", "-metadata", "location="+marks[0],
		"-metadata", "com.apple.quicktime.model="+marks[1], "-metadata", "title="+marks[2], "-metadata", "comment="+marks[3],
		"-metadata", "artist="+marks[4], "-metadata:s:v", "handler_name="+marks[4], "-metadata", "creation_time=2026-01-02T03:04:05Z"))
	for _, mark := range marks {
		if !bytes.Contains(original, []byte(mark)) {
			t.Fatalf("the original does not hold %q, so nothing is tried", mark)
		}
	}
	if _, err := studio.prepare(original); err != nil {
		t.Fatal(err)
	}
	for _, name := range studio.files.PublicFiles() {
		content, _ := studio.files.PublicFile(name)
		for _, mark := range append(marks, "2026-01-02") {
			if bytes.Contains(content, []byte(mark)) {
				t.Errorf("%s holds %q", filepath.Base(name), mark)
			}
		}
	}
}

// An hour takes 0.9 GB at most (SC-006): one moving thing in front of a wall,
// with the grain of a camera. A film whose every pixel changes all the time
// reaches the ceilings; it says how much there can ever be.
func TestAnHourTakesLessThanAGigabyte(t *testing.T) {
	const length, pieces = 24, 24 / pieceSeconds
	for name, tc := range map[string]struct {
		picture string
		most    float64
	}{
		"a lesson":             {"color=gray:size=1920x1080:rate=30,drawbox=x=700+60*sin(3*t):y=300:w=500:h=780:color=brown:t=fill,noise=alls=6:allf=t", 0.9},
		"figures that all run": {figures, 0.91},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			studio := newStudio(t)
			if _, err := studio.prepare(fileBytes(t, plainFilm(t, tc.picture, length))); err != nil {
				t.Fatal(err)
			}
			// The first and the last piece are larger than all others, because a
			// ceiling is a mean over a few seconds. Each comes once an hour, the
			// others 598 times.
			var hour float64
			for _, name := range studio.files.PublicFiles() {
				content, _ := studio.files.PublicFile(name)
				switch filepath.Base(name) {
				case "s00000.ts", fmt.Sprintf("s%05d.ts", pieces-1):
					hour += float64(len(content)) / 1e9
				case soundFile:
					hour += float64(len(content)) / length * 3600 / 1e9
				default:
					hour += float64(len(content)) / (pieces - 2) * (3600/pieceSeconds - 2) / 1e9
				}
			}
			t.Logf("an hour takes %.3f GB", hour)
			if hour > tc.most {
				t.Errorf("an hour takes %.3f GB, want %.2f at most", hour, tc.most)
			}
		})
	}
}

// A recording that lost a part looks whole from its head, and ffmpeg ends
// without an error.
func TestAFilmThatLostAPartIsRefused(t *testing.T) {
	const minutes = 20
	whole := plainFilm(t, "testsrc2=size=160x90:rate=5", minutes*60, "-movflags", "+faststart")
	content := fileBytes(t, whole)
	places := func(streams string, from float64) (first int, count int) {
		first = len(content)
		for _, line := range asked(t, "-select_streams", streams, "-show_entries", "packet=pts_time,pos", whole) {
			second, place, _ := strings.Cut(strings.Trim(line, ","), ",")
			at, _ := strconv.ParseFloat(second, 64)
			position, _ := strconv.Atoi(strings.Trim(place, ","))
			if at >= from && position > 0 {
				first, count = min(first, position), count+1
			}
		}
		return first, count
	}
	t.Run("the last 5 seconds", func(t *testing.T) {
		t.Parallel()
		at, _ := places("v", minutes*60-5)
		_, err := newStudio(t).prepare(content[:at])
		if got := processingFailureCategory(err); err == nil || got != failureVideoFormat {
			t.Errorf("%v is recorded as %s, want %s", err, got, failureVideoFormat)
		}
	})
	t.Run("the sound from the middle on", func(t *testing.T) {
		t.Parallel()
		broken := bytes.Clone(content)
		for _, line := range asked(t, "-select_streams", "a", "-show_entries", "packet=pts_time,size,pos", whole) {
			fields := strings.Split(line, ",")
			at, _ := strconv.ParseFloat(fields[0], 64)
			size, _ := strconv.Atoi(fields[1])
			position, _ := strconv.Atoi(fields[2])
			if at >= minutes*30 {
				copy(broken[position:position+size], bytes.Repeat([]byte{0xff}, size))
			}
		}
		_, err := newStudio(t).prepare(broken)
		if got := processingFailureCategory(err); err == nil || got != failureVideoSound {
			t.Errorf("%v is recorded as %s, want %s", err, got, failureVideoSound)
		}
	})
	t.Run("but not one whose sound goes on for 4 seconds", func(t *testing.T) {
		t.Parallel()
		longer := drawFilm(t, "longer.mp4", arguments(drawn("testsrc2=size=160x90:rate=5:duration=1200"),
			drawn("sine=frequency=440:sample_rate=48000:duration=1204"), h264, []string{"-c:a", "aac"})...)
		result, err := newStudio(t).prepare(fileBytes(t, longer))
		if err != nil || result.TrustedDurationMS < 1199000 || result.TrustedDurationMS > 1204500 {
			t.Errorf("the film lasts %d ms, %v", result.TrustedDurationMS, err)
		}
	})
}

// TestHostileFilms: each ends in its reason within the limits, none makes
// ffmpeg read anything else, and the next film is prepared (FR-037, FR-038).
func TestHostileFilms(t *testing.T) {
	var asked atomic.Int32
	outside := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	defer outside.Close()

	good := fileBytes(t, plainFilm(t, small, 4))
	other := plainFilm(t, small, 4)
	made := func(name string, args ...[]string) []byte {
		return fileBytes(t, drawFilm(t, name, arguments(args...)...))
	}
	entry := func(film []byte, width, height uint16) []byte {
		return editBox(t, film, "moov/trak:0/mdia/minf/stbl/stsd", func(box []byte) []byte {
			// 8 bytes of the box, then 8 of the entry's head, 24 before the size.
			binary.BigEndian.PutUint16(box[8+8+24:], width)
			binary.BigEndian.PutUint16(box[8+8+26:], height)
			return box
		})
	}
	studio := newStudio(t)
	for _, tc := range []struct {
		name string
		film []byte
		want []failureCategory
	}{
		{"cut in the middle", fileBytes(t, plainFilm(t, small, 20, "-movflags", "+faststart"))[:60000], []failureCategory{failureVideoFormat}},
		{"without its end", good[:len(good)/2], []failureCategory{failureVideoFormat}},
		{"a length that lies", editBox(t, editBox(t, editBox(t, good, "moov/trak:0/mdia/mdhd", hundredTimes(16)),
			"moov/trak:0/edts/elst", hundredTimes(8)), "moov/trak:0/mdia/minf/stbl/stts", hundredTimes(8)), []failureCategory{failureVideoFormat}},
		{"20,000 x 20,000", entry(good, 20000, 20000), []failureCategory{failureVideoTooBig, failureVideoFormat}},
		{"larger than it says", entry(made("large.mp4", drawn("testsrc2=size=5120x2880:rate=5"), []string{"-t", "2"}, h264), 1280, 720),
			[]failureCategory{failureVideoTooBig, failureVideoFormat, failureTranscode}},
		{"300 streams", made("many.mp4", drawn(small), drawn(tone), []string{"-t", "2", "-map", "0"},
			manySounds(299), h264, []string{"-c:a", "aac"}), []failureCategory{failureVideoFormat}},
		{"a list of addresses", []byte("#EXTM3U\n#EXTINF:10,\n" + outside.URL + "/film.ts\n#EXT-X-ENDLIST\n"), []failureCategory{failureVideoFormat}},
		{"a list for ffmpeg", []byte("ffconcat version 1.0\nfile " + other + "\n"), []failureCategory{failureVideoFormat}},
		{"pointing to a second file", editBox(t, good, "moov/trak/mdia/minf/dinf/dref", func([]byte) []byte { return reference(other) }),
			[]failureCategory{failureVideoFormat, failureTranscode}},
		{"a picture", made("picture.png", drawn(small), []string{"-frames:v", "1"}), []failureCategory{failureVideoFormat}},
		{"sound only", made("sound.mp4", drawn(tone), []string{"-t", "3", "-c:a", "aac"}), []failureCategory{failureVideoNoPicture}},
		{"a kind that is not allowed", made("kind.mov", drawn(small), []string{"-t", "2", "-c:v", "mjpeg", "-pix_fmt", "yuvj420p"}), []failureCategory{failureVideoFormat}},
		{"sound of a kind that is not allowed", made("kind.mov", drawn(small), drawn(tone), []string{"-t", "2"}, h264, []string{"-c:a", "pcm_mulaw"}),
			[]failureCategory{failureVideoSound}},
		{"sound in Opus", made("opus.mp4", drawn(small), drawn(tone), []string{"-t", "2"}, h264, []string{"-c:a", "libopus"}), []failureCategory{failureVideoSound}},
		{"sound in FLAC", made("flac.mp4", drawn(small), drawn(tone), []string{"-t", "2"}, h264, []string{"-c:a", "flac", "-strict", "-2"}), []failureCategory{failureVideoSound}},
		{"five hours", made("long.mp4", drawn("testsrc2=size=64x64:rate=1/10"), []string{"-t", "18000"}, h264), []failureCategory{failureVideoTooLong}},
		{"no byte of picture", editBox(t, good, "moov/trak:0/mdia/minf/stbl/stsz", func(box []byte) []byte {
			clear(box[12:])
			return box
		}), []failureCategory{failureVideoFormat, failureTranscode}},
		{"nothing at all", []byte("ftyp"), []failureCategory{failureVideoFormat}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			began := time.Now()
			result, err := studio.prepare(tc.film)
			got, right := processingFailureCategory(err), false
			for _, want := range tc.want {
				right = right || got == want
			}
			t.Logf("%s: %v", got, err)
			if err == nil || !right {
				t.Errorf("%v is recorded as %s, want %v", err, got, tc.want)
			}
			if took := time.Since(began); took > filmLookLimit {
				t.Errorf("it took %s", took)
			}
			if files := studio.files.PublicFiles(); result.PublicKey != "" || len(files) != 0 {
				t.Errorf("%d files of %d ms were published", len(files), result.TrustedDurationMS)
				studio = newStudio(t)
			}
		})
	}
	if asked.Load() != 0 {
		t.Errorf("a film made ffmpeg ask for %d addresses", asked.Load())
	}
	if _, err := studio.prepare(good); err != nil {
		t.Errorf("the next film: %v", err)
	}
}

// hundredTimes changes one number of a box.
func hundredTimes(at int) func([]byte) []byte {
	return func(box []byte) []byte {
		binary.BigEndian.PutUint32(box[at:], 100*binary.BigEndian.Uint32(box[at:]))
		return box
	}
}

func manySounds(times int) (maps []string) {
	for range times {
		maps = append(maps, "-map", "1")
	}
	return maps
}

// reference is a list of data references whose one entry is the alias of a file
// elsewhere on the disk, the way QuickTime writes it.
func reference(path string) []byte {
	alias := make([]byte, 4+10)
	text := func(value string, room int) {
		alias = append(alias, byte(min(len(value), room)))
		field := make([]byte, room)
		copy(field, value)
		alias = append(alias, field...)
	}
	text("disk", 27)
	alias = append(alias, make([]byte, 12)...)
	text(filepath.Base(path), 63)
	alias = append(alias, make([]byte, 16)...)
	alias = append(alias, 0, 1, 0, 1)
	alias = append(alias, make([]byte, 16)...)
	alias = binary.BigEndian.AppendUint16(alias, 2)
	alias = binary.BigEndian.AppendUint16(alias, uint16(len(path)))
	alias = append(alias, path...)
	if len(path)%2 == 1 {
		alias = append(alias, 0)
	}
	alias = append(alias, 0xff, 0xff, 0, 0)
	entry := binary.BigEndian.AppendUint32(nil, uint32(len(alias)+8))
	entry = append(append(entry, "alis"...), alias...)
	return append([]byte{0, 0, 0, 0, 0, 0, 0, 1}, entry...)
}
