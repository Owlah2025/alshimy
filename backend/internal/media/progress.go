package media

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ProcessingStage names a phase of the media processing attempt that the
// admin can be told about truthfully.
//
// Only phases that can be measured are representable. CHECKING is fetching the
// original and finding out what it is, by the bytes that arrived. TRANSCODING
// is the long one: FFmpeg reports the media time it has written, and the length
// of the original says what the whole job is. STORING is writing the finished
// film into the public storage, by its files. PACKAGING is what a film that is
// READY has. Everything before PROCESSING — quarantine, scanning, validation —
// is already visible in the Asset Version state and is deliberately not
// restated here as a fake percentage.
type ProcessingStage string

const (
	StageChecking    ProcessingStage = "CHECKING"
	StageTranscoding ProcessingStage = "TRANSCODING"
	StageStoring     ProcessingStage = "STORING"
	StagePackaging   ProcessingStage = "PACKAGING"
)

func (s ProcessingStage) Valid() bool {
	return s == StageChecking || s == StageTranscoding || s == StageStoring || s == StagePackaging
}

// ProgressSink receives measured progress from a processing attempt. It is
// advisory: a sink that fails must never fail the transcode, because losing an
// observation is not a reason to discard finished work.
type ProgressSink interface {
	Progress(ctx context.Context, stage ProcessingStage, percent int)
}

// ProgressProcessor is the optional capability a Processor may add to report
// real progress while it works. The worker uses it when the configured
// processor implements it and falls back to the plain Processor otherwise, so
// a test double or an alternative backend is never forced to invent numbers.
type ProgressProcessor interface {
	Processor
	TranscodeWithProgress(context.Context, ObjectVersion, ProgressSink) (TranscodeResult, error)
}

// ProcessingProgress is the persisted observation for one attempt.
type ProcessingProgress struct {
	Stage        ProcessingStage
	Percent      int
	UpdatedAt    time.Time
	AttemptToken string
}

// ---------------------------------------------------------------------------
// Throttled persistence
// ---------------------------------------------------------------------------

// Progress persistence bounds. A transcode of a one-hour video emits thousands
// of FFmpeg progress blocks; writing each one would turn a read-mostly table
// into a write-amplified one for no extra information a human can perceive.
//
// An observation is written when the percentage advances by at least
// progressPercentStep, when progressMinInterval has elapsed since the last
// write, or when the stage changes. The first and last observation of an
// attempt always write.
const (
	progressPercentStep = 1
	progressMinInterval = time.Second
)

// progressWriter persists throttled progress for exactly one attempt.
//
// It is not safe for concurrent use by design: one attempt has one processor
// goroutine reporting into it.
type progressWriter struct {
	db             *pgxpool.Pool
	assetVersionID string
	attemptToken   string

	written     bool
	lastStage   ProcessingStage
	lastPercent int
	lastWrite   time.Time
	now         func() time.Time
}

func newProgressWriter(db *pgxpool.Pool, assetVersionID, attemptToken string) *progressWriter {
	return &progressWriter{
		db: db, assetVersionID: assetVersionID, attemptToken: attemptToken,
		lastPercent: -1, now: time.Now,
	}
}

// shouldWrite is the throttle decision, kept separate from the database so it
// can be reasoned about and tested without one.
func (w *progressWriter) shouldWrite(stage ProcessingStage, percent int, at time.Time) bool {
	if !w.written {
		return true
	}
	if stage != w.lastStage {
		return true
	}
	if percent >= w.lastPercent+progressPercentStep {
		return true
	}
	return at.Sub(w.lastWrite) >= progressMinInterval
}

// Progress records one observation, subject to the throttle. Out-of-range and
// backwards values are clamped rather than rejected: a processor that reports
// nonsense must not be able to write nonsense, and must not be able to fail
// the job either.
func (w *progressWriter) Progress(ctx context.Context, stage ProcessingStage, percent int) {
	if !stage.Valid() {
		return
	}
	percent = clampPercent(percent)
	if w.written && percent < w.lastPercent {
		// Monotonic within an attempt, through all of its steps: a late or
		// jittery report never moves the admin's bar backwards.
		percent = w.lastPercent
	}
	at := w.now().UTC()
	if !w.shouldWrite(stage, percent, at) {
		return
	}
	if err := writeProcessingProgress(ctx, w.db, w.assetVersionID, w.attemptToken, stage, percent); err != nil {
		// Advisory: a lost observation costs the admin one refresh, while
		// failing here would discard real transcoding work.
		return
	}
	w.written = true
	w.lastStage = stage
	w.lastPercent = percent
	w.lastWrite = at
}

func clampPercent(percent int) int {
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// writeProcessingProgress is the only statement that advances an observation.
//
// It writes only while the version is still PROCESSING, under the same attempt
// token, under a lease that is still valid by DATABASE time, and only forwards.
// A write from an abandoned attempt, one whose lease has lapsed, or one that
// lands after the version reached READY or PROCESS_FAILED, affects no rows.
//
// The expiry predicate matters independently of the token: recovery is a
// periodic pass, so between a lease expiring and recovery reclaiming the row the
// token is still the expired worker's own. Without `work_lease_expires_at >
// now()` that worker could keep reporting progress for work no longer authorized
// — showing an admin a live percentage for an attempt that is about to be
// torn down. The timestamp is written by the database clock for the same reason.
func writeProcessingProgress(
	ctx context.Context,
	db *pgxpool.Pool,
	assetVersionID, attemptToken string,
	stage ProcessingStage,
	percent int,
) error {
	_, err := db.Exec(ctx, `
		UPDATE media_asset_versions
		SET processing_stage = $2,
		    processing_progress_percent = $3,
		    processing_updated_at = now(),
		    processing_attempt_token = $4
		WHERE id = $1::uuid
		  AND state = 'PROCESSING'
		  AND processing_attempt_token = $4
		  AND work_claim_token = $4
		  AND work_lease_expires_at > now()
		  AND (processing_progress_percent IS NULL OR processing_progress_percent <= $3)
	`, assetVersionID, string(stage), int16(percent), attemptToken)
	if err != nil {
		return fmt.Errorf("recording media processing progress: %w", err)
	}
	return nil
}

// ---------------------------------------------------------------------------
// FFmpeg structured progress
// ---------------------------------------------------------------------------

// scanFFmpegProgress reads FFmpeg's machine-readable `-progress` stream and
// reports the media time written so far.
//
// The stream is key=value lines in blocks terminated by `progress=continue` or
// `progress=end`. Only that structured form is parsed; the human-oriented
// stderr status line is never interpreted, because its layout is a
// presentation detail FFmpeg is free to change.
//
// `out_time_us` is preferred. `out_time_ms` is read as a fallback and is
// treated as microseconds, which is what FFmpeg actually emits under that
// misspelled key.
func scanFFmpegProgress(reader io.Reader, onOutTime func(time.Duration)) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var pending time.Duration
	var havePending bool

	for scanner.Scan() {
		key, value, found := strings.Cut(strings.TrimSpace(scanner.Text()), "=")
		if !found {
			continue
		}
		switch key {
		case "out_time_us", "out_time_ms":
			micros, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err != nil || micros < 0 {
				// "N/A" appears before the first frame is written.
				continue
			}
			pending = time.Duration(micros) * time.Microsecond
			havePending = true
		case "progress":
			if havePending && onOutTime != nil {
				onOutTime(pending)
			}
			havePending = false
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("reading ffmpeg progress stream: %w", err)
	}
	return nil
}

// filmProgress maps the steps of one try onto one percentage: 0 to 5 for
// fetching and looking, to 90 for the time in the film that ffmpeg has reached,
// to 99 for storing. 100 belongs to the film that is ready.
type filmProgress struct {
	ctx  context.Context
	sink ProgressSink
}

func (p filmProgress) fetched(bytes, of int64) {
	p.report(StageChecking, 0, 5, float64(bytes)/float64(of))
}

func (p filmProgress) prepared(at, of time.Duration) {
	p.report(StageTranscoding, 5, 90, float64(at)/float64(of))
}

func (p filmProgress) stored(files, of int) {
	p.report(StageStoring, 90, 99, float64(files)/float64(of))
}

func (p filmProgress) report(stage ProcessingStage, from, to int, share float64) {
	if p.sink != nil {
		// Nothing of nothing is no number, and counts as nothing.
		if math.IsNaN(share) {
			share = 0
		}
		p.sink.Progress(p.ctx, stage, from+int(float64(to-from)*min(max(share, 0), 1)))
	}
}
