package media

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The exact shape FFmpeg writes to `-progress pipe:1`: repeated key=value
// blocks, each closed by a `progress=` line. `N/A` appears before the first
// frame is written, and the misspelled `out_time_ms` key actually carries
// microseconds.
const ffmpegProgressFixture = `bitrate=N/A
total_size=0
out_time_us=N/A
out_time_ms=N/A
out_time=N/A
speed=   0x
progress=continue
frame=48
fps=0.00
bitrate=1234.5kbits/s
total_size=98304
out_time_us=2000000
out_time_ms=2000000
out_time=00:00:02.000000
speed=3.91x
progress=continue
frame=240
fps=120.00
out_time_us=10000000
out_time_ms=10000000
out_time=00:00:10.000000
progress=continue
frame=480
out_time_us=20000000
out_time=00:00:20.000000
progress=end
`

func TestScanFFmpegProgressReportsProcessedMediaTime(t *testing.T) {
	var observed []time.Duration
	if err := scanFFmpegProgress(strings.NewReader(ffmpegProgressFixture), func(d time.Duration) {
		observed = append(observed, d)
	}); err != nil {
		t.Fatalf("scanFFmpegProgress: %v", err)
	}
	want := []time.Duration{2 * time.Second, 10 * time.Second, 20 * time.Second}
	if len(observed) != len(want) {
		t.Fatalf("observed %v, want %v", observed, want)
	}
	for i := range want {
		if observed[i] != want[i] {
			t.Fatalf("observation %d = %v, want %v", i, observed[i], want[i])
		}
	}
}

// A block whose only time value is `N/A` must report nothing rather than zero:
// "not started" and "at the very beginning" are different facts.
func TestScanFFmpegProgressIgnoresUnavailableTimes(t *testing.T) {
	var calls int
	if err := scanFFmpegProgress(strings.NewReader("out_time_us=N/A\nprogress=continue\n"), func(time.Duration) {
		calls++
	}); err != nil {
		t.Fatalf("scanFFmpegProgress: %v", err)
	}
	if calls != 0 {
		t.Fatalf("reported %d observations for an N/A block, want 0", calls)
	}
}

// The human-oriented status line is never interpreted. It carries no `=`-keyed
// structure, so nothing in it can be mistaken for progress.
func TestScanFFmpegProgressIgnoresHumanStatusOutput(t *testing.T) {
	var calls int
	human := "frame=  240 fps=120 q=28.0 size=   98304kB time=00:00:10.00 bitrate=1234.5kbits/s\n"
	if err := scanFFmpegProgress(strings.NewReader(human), func(time.Duration) { calls++ }); err != nil {
		t.Fatalf("scanFFmpegProgress: %v", err)
	}
	if calls != 0 {
		t.Fatalf("reported %d observations from a status line, want 0", calls)
	}
}

type heard []string

func (h *heard) Progress(_ context.Context, stage ProcessingStage, percent int) {
	*h = append(*h, fmt.Sprintf("%s %d", stage, percent))
}

// One percentage goes through all steps of a try and never claims 100, which
// belongs to the film that is ready.
func TestProgressGoesThroughAllStepsOfATry(t *testing.T) {
	const duration = 100 * time.Second
	for name, tc := range map[string]struct {
		report func(filmProgress)
		want   string
	}{
		"nothing fetched":             {func(p filmProgress) { p.fetched(0, 1000) }, "CHECKING 0"},
		"half fetched":                {func(p filmProgress) { p.fetched(500, 1000) }, "CHECKING 2"},
		"all fetched":                 {func(p filmProgress) { p.fetched(1000, 1000) }, "CHECKING 5"},
		"ffmpeg begins":               {func(p filmProgress) { p.prepared(0, duration) }, "TRANSCODING 5"},
		"half of the film":            {func(p filmProgress) { p.prepared(50*time.Second, duration) }, "TRANSCODING 47"},
		"the end of the film":         {func(p filmProgress) { p.prepared(duration, duration) }, "TRANSCODING 90"},
		"more than the film":          {func(p filmProgress) { p.prepared(500*time.Second, duration) }, "TRANSCODING 90"},
		"a film without a length":     {func(p filmProgress) { p.prepared(0, 0) }, "TRANSCODING 5"},
		"the first of 9 files stored": {func(p filmProgress) { p.stored(1, 9) }, "STORING 91"},
		"everything stored":           {func(p filmProgress) { p.stored(9, 9) }, "STORING 99"},
	} {
		var sink heard
		tc.report(filmProgress{ctx: context.Background(), sink: &sink})
		if len(sink) != 1 || sink[0] != tc.want {
			t.Errorf("%s: %v, want %s", name, sink, tc.want)
		}
	}
	filmProgress{ctx: context.Background()}.stored(1, 2)
}

func TestProgressWriterThrottlesPersistence(t *testing.T) {
	base := time.Unix(1_700_000_000, 0).UTC()
	w := newProgressWriter(nil, "asset", "attempt")

	if !w.shouldWrite(StageTranscoding, 0, base) {
		t.Fatal("the first observation of an attempt must always be written")
	}
	// Simulate that write landing.
	w.written, w.lastStage, w.lastPercent, w.lastWrite = true, StageTranscoding, 4, base

	if w.shouldWrite(StageTranscoding, 4, base.Add(200*time.Millisecond)) {
		t.Fatal("an unchanged percentage inside the interval must not be written")
	}
	if !w.shouldWrite(StageTranscoding, 5, base.Add(10*time.Millisecond)) {
		t.Fatal("a one-point advance must be written")
	}
	if !w.shouldWrite(StageTranscoding, 4, base.Add(progressMinInterval)) {
		t.Fatal("a heartbeat at the interval must be written")
	}
	if !w.shouldWrite(StagePackaging, 4, base.Add(10*time.Millisecond)) {
		t.Fatal("a stage change must be written")
	}
}

func TestProgressWriterHoldsProgressMonotonicWithinAnAttempt(t *testing.T) {
	w := newProgressWriter(nil, "asset", "attempt")
	w.written, w.lastStage, w.lastPercent = true, StageTranscoding, 40
	// A nil pool would panic on a real write, so reaching writeProcessingProgress
	// is itself the failure this asserts against.
	w.now = func() time.Time { return time.Unix(0, 0) }
	w.lastWrite = time.Unix(0, 0)
	w.Progress(t.Context(), StageTranscoding, 12)
	if w.lastPercent != 40 {
		t.Fatalf("lastPercent = %d, want the observation to be held at 40", w.lastPercent)
	}
}

func TestProgressWriterRejectsUnknownStages(t *testing.T) {
	w := newProgressWriter(nil, "asset", "attempt")
	// A nil pool means any attempt to persist would panic.
	w.Progress(t.Context(), ProcessingStage("MASHING"), 50)
	if w.written {
		t.Fatal("an unknown stage must never be persisted")
	}
}

func TestClampPercentBoundsTheReportedRange(t *testing.T) {
	for _, tc := range []struct{ in, want int }{{-5, 0}, {0, 0}, {50, 50}, {100, 100}, {140, 100}} {
		if got := clampPercent(tc.in); got != tc.want {
			t.Fatalf("clampPercent(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestProcessingStageValidity(t *testing.T) {
	if !StageTranscoding.Valid() || !StagePackaging.Valid() {
		t.Fatal("the pipeline's own stages must be valid")
	}
	if ProcessingStage("SCANNING").Valid() {
		t.Fatal("a stage the processing pipeline does not have must not be valid")
	}
}
