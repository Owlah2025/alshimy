package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
)

// kitchen is a processor with a storage in memory and scripts for ffmpeg and
// ffprobe, which write down what they are asked for.
type kitchen struct {
	*FFmpegProcessor
	files  *mediatest.Storage
	object ObjectVersion
	log    string

	mu     sync.Mutex
	steps  []FilmStep
	report []string
}

const (
	twoStreams = `{"streams":[{"index":0,"codec_type":"video","codec_name":"h264","width":1920,"height":1080,"start_time":"0.0","duration":"12.0"},` +
		`{"index":1,"codec_type":"audio","codec_name":"aac","channels":2,"sample_rate":"48000","start_time":"0.0","duration":"12.0"}]}`
	// goodRun makes two levels of two pieces and the sound, as ffmpeg does.
	goodRun = `for level in 720p 480p; do
  printf 'G\000\000\000\001\147\115\100\037 first piece' > $level/s00000.ts
  printf 'second' > $level/s00001.ts
  printf '#EXTM3U\n#EXTINF:6.0,\ns00000.ts\n#EXTINF:6.0,\ns00001.ts\n#EXT-X-ENDLIST\n' > $level/playlist.m3u8
done
printf 'sound' > sound.mp3
printf 'out_time_us=6000000\nprogress=continue\nout_time_us=6000000\nprogress=continue\nout_time_us=12000000\nprogress=end\n'
`
)

func newKitchen(t *testing.T, run string) *kitchen {
	t.Helper()
	directory := t.TempDir()
	k := &kitchen{files: mediatest.New(), log: filepath.Join(directory, "log")}
	script := func(name, body string) string {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, []byte("#!/bin/sh\necho \""+name+" $*\" >> "+k.log+"\nenv >> "+k.log+".env\n"+body), 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ffprobe := script("ffprobe", `case "$*" in
*nofind_stream_info*) echo '`+twoStreams+`' ;;
*packet.mov) echo '{"streams":[{"index":0,"codec_type":"video","pix_fmt":"yuv420p"}]}' ;;
*.ts) echo '{"streams":[{"index":0,"codec_type":"video","width":1280,"height":720,"avg_frame_rate":"30/1"}]}' ;;
*sound.mp3) echo '{"format":{"duration":"12.0"}}' ;;
esac
`)
	ffmpeg := script("ffmpeg", "case \"$*\" in *-frames:v*) exit 0 ;; esac\n"+run)
	processor, err := NewFFmpegProcessor(k.files, ffmpeg, ffprobe, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	processor.pause = 0
	processor.ObserveSteps(func(step FilmStep) { k.steps = append(k.steps, step) })
	k.FFmpegProcessor = processor
	original := []byte(strings.Repeat("the film ", 100))
	sum := sha256.Sum256(original)
	k.object = ObjectVersion{
		AssetVersionID: uuid.NewString(), StorageObjectKey: "quarantine/film", ProcessingOperationID: "operation-1",
		ExpectedSHA256Hex: hex.EncodeToString(sum[:]), SizeBytes: int64(len(original)), Title: "درس تجريبي",
	}
	k.object.StorageObjectVersion = k.files.PutPrivate(k.object.StorageObjectKey, original)
	return k
}

func (k *kitchen) Progress(_ context.Context, stage ProcessingStage, percent int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.report = append(k.report, fmt.Sprintf("%s %d", stage, percent))
}

func (k *kitchen) prepare(ctx context.Context) (TranscodeResult, error) {
	return k.TranscodeWithProgress(ctx, k.object, k)
}

func (k *kitchen) lines(t *testing.T, suffix string) string {
	t.Helper()
	text, err := os.ReadFile(k.log + suffix)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(text)
}

// stored lists the names of the film in the order in which they were written.
func (k *kitchen) stored() func() []string {
	var mu sync.Mutex
	var names []string
	k.files.Before = func(_ context.Context, operation, key string) error {
		if operation == "publish" {
			mu.Lock()
			defer mu.Unlock()
			names = append(names, strings.TrimPrefix(key, processingOutputPrefix(k.object.AssetVersionID, k.object.ProcessingOperationID)+"/"))
		}
		return nil
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(names)
	}
}

func scratchLeft(t *testing.T) []string {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(os.TempDir(), scratchPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return left
}

func TestOneRunMakesAWholeFilmAndStoresTheListOfLevelsLast(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("S3_SECRET_KEY", "made-up-key")
	k := newKitchen(t, goodRun)
	stored := k.stored()
	result, err := k.prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	prefix := processingOutputPrefix(k.object.AssetVersionID, "operation-1")
	if result.OutputPrefix != prefix || result.PublicKey != prefix+"/master.m3u8" || result.SoundKey != prefix+"/sound.mp3" ||
		result.SoundSizeBytes != 5 || result.TrustedDurationMS != 12000 {
		t.Errorf("the film is %+v", result)
	}
	if err := validateTranscodeCompletion(k.object.AssetVersionID, "operation-1", result); err != nil {
		t.Errorf("the film would be refused: %v", err)
	}
	if len(result.Renditions) != 2 || result.Renditions[0].Name != "720p" || result.Renditions[1].Name != "480p" ||
		result.Renditions[0].Width != 1280 || result.Renditions[0].DurationMS != 12000 || result.Renditions[0].BitrateKbps < 1 {
		t.Errorf("the levels are %+v", result.Renditions)
	}

	names := stored()
	slices.Sort(names[:4])
	slices.Sort(names[4:6])
	want := []string{
		"480p/s00000.ts", "480p/s00001.ts", "720p/s00000.ts", "720p/s00001.ts",
		"480p/playlist.m3u8", "720p/playlist.m3u8", "sound.mp3", "master.m3u8",
	}
	if !slices.Equal(names, want) {
		t.Errorf("stored %v, want %v", names, want)
	}
	if got := strings.Count(k.lines(t, ""), "-progress pipe:1 "); got != 1 {
		t.Errorf("ffmpeg ran %d times, want one run for everything", got)
	}
	if environment := k.lines(t, ".env"); strings.Contains(environment, "made-up-key") || !strings.Contains(environment, "PATH=") {
		t.Errorf("the environment of ffmpeg and ffprobe:\n%s", environment)
	}

	// 6 seconds twice are no news, and no step goes back.
	var transcoding []string
	last := -1
	for _, line := range k.report {
		var stage string
		var percent int
		if _, err := fmt.Sscanf(line, "%s %d", &stage, &percent); err != nil || percent < last || percent > 99 {
			t.Fatalf("the progress was %v", k.report)
		}
		last = percent
		if stage == string(StageTranscoding) {
			transcoding = append(transcoding, line)
		}
	}
	if !slices.Equal(transcoding, []string{"TRANSCODING 47", "TRANSCODING 90"}) || k.report[len(k.report)-1] != "STORING 99" {
		t.Errorf("the progress was %v", k.report)
	}
	var steps []string
	for _, step := range k.steps {
		if step.AssetVersionID != k.object.AssetVersionID || step.Err != nil {
			t.Errorf("step %+v", step)
		}
		steps = append(steps, step.Name)
	}
	if want := []string{"fetch", "look", "transcode", "check", "store", "clean_up"}; !slices.Equal(steps, want) {
		t.Errorf("the steps were %v, want %v", steps, want)
	}
	if left := scratchLeft(t); len(left) != 0 {
		t.Errorf("left in the scratch folder: %v", left)
	}
}

// All or nothing: whatever is wrong with the result is seen before a visitor's
// address can exist, and most of it before anything is stored.
func TestABrokenResultIsNeverStored(t *testing.T) {
	broken := func(line string) string {
		return strings.Replace(goodRun, "printf 'sound' > sound.mp3\n", "printf 'sound' > sound.mp3\n"+line+"\n", 1)
	}
	for name, tc := range map[string]struct {
		run  string
		want failureCategory
	}{
		"ffmpeg fails":             {"echo 'moov atom' >&2\nexit 1\n", failureTranscode},
		"a level is missing":       {broken("rm -r 480p"), failureTranscode},
		"a piece is missing":       {broken("rm 480p/s00001.ts"), failureTranscode},
		"a piece is empty":         {broken(": > 720p/s00001.ts"), failureTranscode},
		"a piece is a link":        {broken("rm 720p/s00001.ts; ln -s /etc/hostname 720p/s00001.ts"), failureTranscode},
		"a list is open":           {broken("printf '#EXTM3U\\n#EXTINF:12.0,\\ns00000.ts\\n' > 720p/playlist.m3u8"), failureTranscode},
		"a level is shorter":       {broken("printf '#EXTM3U\\n#EXTINF:6.0,\\ns00000.ts\\n#EXT-X-ENDLIST\\n' > 480p/playlist.m3u8"), failureVideoFormat},
		"the sound is missing":     {broken("rm sound.mp3"), failureVideoSound},
		"the sound is empty":       {broken(": > sound.mp3"), failureVideoSound},
		"a piece without a codec":  {broken("printf 'nothing' > 720p/s00000.ts"), failureTranscode},
		"a list with other places": {broken("printf '#EXTM3U\\n#EXTINF:12.0,\\n../720p/s00000.ts\\n#EXT-X-ENDLIST\\n' > 480p/playlist.m3u8"), failureTranscode},
	} {
		t.Run(name, func(t *testing.T) {
			k := newKitchen(t, tc.run)
			_, err := k.prepare(context.Background())
			if got := processingFailureCategory(err); err == nil || got != tc.want {
				t.Errorf("%v is recorded as %s, want %s", err, got, tc.want)
			}
			if stored := k.files.PublicFiles(); len(stored) != 0 {
				t.Errorf("stored all the same: %v", stored)
			}
		})
	}
}

func TestAFileThatCannotBeStoredEndsTheTryBeforeTheListOfLevels(t *testing.T) {
	for _, refused := range []string{"720p/s00001.ts", "480p/playlist.m3u8", "sound.mp3", "master.m3u8"} {
		t.Run(refused, func(t *testing.T) {
			k := newKitchen(t, goodRun)
			var tries int
			var mu sync.Mutex
			k.files.Before = func(_ context.Context, operation, key string) error {
				if operation == "publish" && strings.HasSuffix(key, refused) {
					// The pieces are sent side by side: another one is there first, so
					// that there is something the processor could delete.
					for deadline := time.Now().Add(10 * time.Second); len(k.files.PublicFiles()) == 0 && time.Now().Before(deadline); {
						time.Sleep(time.Millisecond)
					}
					mu.Lock()
					defer mu.Unlock()
					tries++
					return errors.New("the storage has a bad day")
				}
				return nil
			}
			_, err := k.prepare(context.Background())
			if !errors.Is(err, ErrStorageUnavailable) || tries != storageTries {
				t.Errorf("%d tries and %v", tries, err)
			}
			for _, name := range k.files.PublicFiles() {
				if strings.HasSuffix(name, "master.m3u8") {
					t.Error("the list of levels is there")
				}
			}
			// Deleting is the decision of the worker, which asks the database first.
			if len(k.files.PublicFiles()) == 0 {
				t.Error("the processor deleted what it had stored")
			}
			if err := k.CleanupAttempt(context.Background(), k.object.AssetVersionID, k.object.ProcessingOperationID); err != nil || len(k.files.PublicFiles()) != 0 {
				t.Errorf("after the clean-up: %v, %v", k.files.PublicFiles(), err)
			}
		})
	}
	k := newKitchen(t, goodRun)
	var refusals int
	k.files.Before = func(_ context.Context, operation, key string) error {
		if operation == "publish" && strings.HasSuffix(key, "master.m3u8") && refusals < storageTries-1 {
			refusals++
			return errors.New("the storage has a bad moment")
		}
		return nil
	}
	if _, err := k.prepare(context.Background()); err != nil {
		t.Errorf("the third try was good and the film failed: %v", err)
	}
}

// cutLine ends an answer of the storage in the middle.
type cutLine struct {
	*mediatest.Storage
	after   int64
	cuts    int
	offsets []int64
}

func (c *cutLine) OpenObjectVersion(ctx context.Context, key, version string, offset int64) (io.ReadCloser, error) {
	c.offsets = append(c.offsets, offset)
	body, err := c.Storage.OpenObjectVersion(ctx, key, version, offset)
	if err != nil || c.cuts == 0 {
		return body, err
	}
	c.cuts--
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(io.LimitReader(body, c.after), brokenLine{}), body}, nil
}

type brokenLine struct{}

func (brokenLine) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestTheOriginalGoesOnFromTheByteThatArrived(t *testing.T) {
	k := newKitchen(t, goodRun)
	line := &cutLine{Storage: k.files, after: 400, cuts: 1}
	k.store = line
	if _, err := k.prepare(context.Background()); err != nil || !slices.Equal(line.offsets, []int64{0, 400}) {
		t.Errorf("read from %v (%v), want 0 and then 400", line.offsets, err)
	}

	k = newKitchen(t, goodRun)
	line = &cutLine{Storage: k.files, after: 100, cuts: 3}
	k.store = line
	if _, err := k.prepare(context.Background()); !errors.Is(err, ErrStorageUnavailable) || !slices.Equal(line.offsets, []int64{0, 100, 200}) {
		t.Errorf("read from %v and ended with %v", line.offsets, err)
	}
}

func TestAnOriginalThatChangedIsNotLookedAt(t *testing.T) {
	for name, change := range map[string]func(*kitchen){
		"another object at its key": func(k *kitchen) { k.files.PutPrivate(k.object.StorageObjectKey, []byte("something else")) },
		"it is gone": func(k *kitchen) {
			_ = k.files.DeleteMultipartObject(context.Background(), k.object.StorageObjectKey, k.object.StorageObjectVersion)
		},
		"other bytes under its version": func(k *kitchen) { k.object.ExpectedSHA256Hex = strings.Repeat("0", 64) },
		"another size":                  func(k *kitchen) { k.object.SizeBytes++ },
		"no checksum":                   func(k *kitchen) { k.object.ExpectedSHA256Hex = "" },
	} {
		t.Run(name, func(t *testing.T) {
			k := newKitchen(t, goodRun)
			change(k)
			if _, err := k.prepare(context.Background()); !errors.Is(err, ErrOriginalChanged) {
				t.Errorf("the try ended with %v", err)
			}
			if asked := k.lines(t, ""); asked != "" {
				t.Errorf("the file was opened: %s", asked)
			}
		})
	}
}

// A full disk says nothing about the film. It gets another try, and a file that
// cannot be read does not.
func TestAFullDiskIsNotAFaultOfTheFilm(t *testing.T) {
	for said, want := range map[string]failureCategory{
		"Error writing trailer: No space left on device": failureStorageUnavailable,
		"Invalid data found when processing input":       failureVideoFormat,
	} {
		k := newKitchen(t, goodRun)
		if err := os.WriteFile(k.ffmpegPath, []byte("#!/bin/sh\necho '"+said+"' >&2\nexit 1\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		_, err := k.prepare(context.Background())
		if got := processingFailureCategory(err); got != want {
			t.Errorf("%q is recorded as %s, want %s (%v)", said, got, want, err)
		}
	}
}

// The processor has no limit of its own for a film: the worker's context is the
// only one, and it ends ffmpeg at once.
func TestTheContextOfTheWorkerEndsFFmpeg(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	k := newKitchen(t, "printf 'out_time_us=1000000\\nprogress=continue\\n'\nexec sleep 30\n")
	k.processingTimeout = time.Millisecond
	ctx, cancel := context.WithCancelCause(context.Background())
	why := errors.New("the film was removed")
	go func() {
		for range 1000 {
			k.mu.Lock()
			begun := slices.Contains(k.report, "TRANSCODING 12")
			k.mu.Unlock()
			if begun {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		cancel(why)
	}()
	began := time.Now()
	if _, err := k.prepare(ctx); err == nil || context.Cause(ctx) != why {
		t.Fatalf("the try ended with %v and %v", err, context.Cause(ctx))
	}
	if took := time.Since(began); took > 10*time.Second {
		t.Errorf("ffmpeg went on for %s", took)
	}
	if files := k.files.PublicFiles(); len(files) != 0 {
		t.Errorf("stored: %v", files)
	}
	if left := scratchLeft(t); len(left) != 0 {
		t.Errorf("left in the scratch folder: %v", left)
	}
}

func TestFFmpegProcessorRejectsInvalidTimeout(t *testing.T) {
	if _, err := NewFFmpegProcessor(mediatest.New(), "ffmpeg", "ffprobe", -time.Second); err == nil {
		t.Fatal("negative processing timeout was accepted")
	}
}

func TestProcessorDiagnosticsAreBounded(t *testing.T) {
	var diagnostics cappedBuffer
	payload := make([]byte, maxProcessorDiagnosticBytes*4)
	for i := range payload {
		payload[i] = 'x'
	}
	if _, err := diagnostics.Write(payload); err != nil {
		t.Fatal(err)
	}
	if got := len(diagnostics.data); got != maxProcessorDiagnosticBytes {
		t.Fatalf("retained diagnostics=%d, want %d", got, maxProcessorDiagnosticBytes)
	}
	if diagnostics.omitted != len(payload)-maxProcessorDiagnosticBytes {
		t.Fatalf("omitted diagnostics=%d", diagnostics.omitted)
	}
}

func TestProcessingOutputPrefixIsAttemptScopedAndInjectionSafe(t *testing.T) {
	first := processingOutputPrefix("version-1", "operation-1")
	second := processingOutputPrefix("version-1", "operation-2")
	if first == second {
		t.Fatal("two processing attempts shared an output prefix")
	}
	malicious := processingOutputPrefix("version-1", "../../other-course?signature=secret")
	if malicious == "" || malicious == first || filepath.Base(malicious) == "other-course?signature=secret" {
		t.Fatalf("operation identity influenced object path: %q", malicious)
	}
	result := TranscodeResult{
		TrustedDurationMS: 1,
		OutputPrefix:      first,
		Renditions: []Rendition{{
			Name: "720p", StorageObjectKey: "media/other/hls/720p/playlist.m3u8",
		}},
	}
	if err := validateTranscodeCompletion("version-1", "operation-1", result); !errors.Is(err, ErrValidation) {
		t.Fatalf("cross-prefix rendition error=%v, want ErrValidation", err)
	}
}
