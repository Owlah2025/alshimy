package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// FFmpegProcessor prepares films (spec 005, contracts/media-pipeline.md) and
// recorded answers (voice.go), and reads the length of MP3s. It reads only the exact stored object that was
// checked, and it writes a film only into the folder of its own try. It decides
// nothing about a lesson.
type FFmpegProcessor struct {
	store       ProcessingStore
	ffmpegPath  string
	ffprobePath string
	// processingTimeout is the general limit. Films have their own (filmLimits).
	processingTimeout time.Duration
	// pause is the wait before a second and a third try of the storage.
	pause    time.Duration
	observed func(FilmStep)
}

// ProcessingStore reads originals by their exact identity, writes films into the
// public storage and recorded answers into the private one.
type ProcessingStore interface {
	DownloadToFileVersion(ctx context.Context, key, version string) (string, func(), error)
	OpenObjectVersion(ctx context.Context, key, version string, offset int64) (io.ReadCloser, error)
	PutPublicFile(ctx context.Context, publicKey, localPath, title string) error
	DeletePublicFolders(ctx context.Context, folders ...string) ([]string, error)
	PutObject(ctx context.Context, key string, body []byte, contentType string) error
	DeletePrefix(ctx context.Context, prefix string) error
}

// FilmStep is one step of a try that has ended, for the log.
type FilmStep struct {
	AssetVersionID string
	Name           string
	Took           time.Duration
	Err            error
}

// Failure is the class of what went wrong, or "" when nothing did. The error
// itself can name files and quote ffmpeg.
func (s FilmStep) Failure() string {
	switch {
	case s.Err == nil:
		return ""
	case errors.Is(s.Err, context.Canceled), errors.Is(s.Err, errClaimLost), errors.Is(s.Err, errWorkerEnds):
		return "STOPPED"
	}
	return string(processingFailureCategory(s.Err))
}

// ObserveSteps tells observe the end of every step. It is called once, before
// the first film.
func (p *FFmpegProcessor) ObserveSteps(observe func(FilmStep)) { p.observed = observe }

// CleanupAttempt removes only the folder of one try. Callers ask the database
// first whether a film lives there (cleanupAttemptSafeWithDB).
func (p *FFmpegProcessor) CleanupAttempt(ctx context.Context, assetVersionID, operationID string) error {
	_, err := p.store.DeletePublicFolders(ctx, processingOutputPrefix(assetVersionID, operationID)+"/")
	return err
}

func NewFFmpegProcessor(store ProcessingStore, ffmpegPath, ffprobePath string, processingTimeout time.Duration) (*FFmpegProcessor, error) {
	if store == nil {
		return nil, fmt.Errorf("media ffmpeg storage is required")
	}
	if strings.TrimSpace(ffmpegPath) == "" || strings.TrimSpace(ffprobePath) == "" {
		return nil, fmt.Errorf("media ffmpeg and ffprobe paths are required")
	}
	if processingTimeout == 0 {
		processingTimeout = DefaultProcessingTimeout
	}
	if processingTimeout <= 0 {
		return nil, fmt.Errorf("media processing timeout must be positive")
	}
	return &FFmpegProcessor{
		store: store, ffmpegPath: ffmpegPath, ffprobePath: ffprobePath,
		processingTimeout: processingTimeout, pause: 2 * time.Second,
	}, nil
}

// filmLevel is a size in which visitors get a film. A film is fitted into the
// box and never made larger (Q3).
type filmLevel struct {
	Name          string
	Width, Height int
	// MaxKbps is the ceiling of the picture; the size comes from -crf.
	MaxKbps int
}

var filmLevels = []filmLevel{
	{Name: "720p", Width: 1280, Height: 720, MaxKbps: 1200},
	{Name: "480p", Width: 854, Height: 480, MaxKbps: 500},
}

// levelsOf are the levels of a film, the largest first. A film that does not
// fill the larger box gets one level, in its own size when it is small.
func levelsOf(f film) []filmLevel {
	if f.width >= filmLevels[0].Width || f.height >= filmLevels[0].Height {
		return filmLevels
	}
	return filmLevels[1:]
}

// The names inside the scratch folder. Nothing from outside is part of one.
const (
	originalFile = "original"
	soundFile    = "sound.mp3"
	masterFile   = "master.m3u8"
	levelList    = "playlist.m3u8"
	pieceSeconds = 6
)

// filmArguments is the one run of ffmpeg: every level and the sound. The film is
// opened twice, once for the picture and once for the sound. A page of text can
// stay for an hour, and its repeats are written only when the next picture is
// found. One reader would come to it with the sound of the whole hour in memory;
// the reader of the sound waits for the picture.
func filmArguments(f film, levels []filmLevel) []string {
	end := exactSeconds(f.end() * 101 / 100)
	common := []string{"-map_metadata", "-1", "-map_chapters", "-1", "-sn", "-dn", "-t", end}
	sound := func(encoder string, at int) []string {
		if !f.hasSound() {
			return nil
		}
		return []string{"-map", fmt.Sprintf("[sound%d]", at), "-c:a", encoder, "-b:a", "64k"}
	}
	reader := append(fromOutside(), "-i", originalFile)
	args := slices.Concat(
		[]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-progress", "pipe:1", "-nostats", "-threads", "2"}, reader)
	filters := []string{"-filter_complex_threads", "2", "-filter_complex", pictureFilters(f, levels)}
	if f.hasSound() {
		args = append(args, reader...)
		filters = append(filters, "-filter_complex", soundFilters(f, len(levels)+1))
	}
	args = append(args, filters...)
	for index, level := range levels {
		args = slices.Concat(args, []string{"-map", fmt.Sprintf("[picture%d]", index)}, sound("aac", index), common, []string{
			"-c:v", "libx264", "-profile:v", "main", "-preset", "veryfast", "-threads", "2", "-crf", "23",
			"-maxrate", fmt.Sprintf("%dk", level.MaxKbps), "-bufsize", fmt.Sprintf("%dk", 2*level.MaxKbps),
			"-sc_threshold", "0", "-force_key_frames", "expr:gte(t,n_forced*2)",
			// Sound that is there before its picture waits for it. Without this
			// ffmpeg writes it after 10 seconds into the piece it is at.
			"-max_interleave_delta", "0",
			"-f", "hls", "-hls_time", strconv.Itoa(pieceSeconds), "-hls_playlist_type", "vod",
			"-hls_segment_filename", level.Name + "/s%05d.ts", level.Name + "/" + levelList,
		})
	}
	if f.hasSound() {
		args = slices.Concat(args, sound("libmp3lame", len(levels)), common, []string{"-f", "mp3", soundFile})
	}
	return args
}

// pictureFilters turns, makes smaller, corrects the colours and thins out to 30
// pictures a second once for all levels. A film of fewer than 10, such as one
// drawing under a voice, shows each picture several times: ffmpeg holds back a
// number of pictures, and the sound waits for them. ffmpeg itself turns a film
// that was held upright before the first filter. When the picture ends before the
// sound, its last one stays: also one that is shorter than the time between two
// pictures, which would be left out otherwise.
func pictureFilters(f film, levels []filmLevel) string {
	fit := func(level filmLevel) string {
		return fmt.Sprintf("scale=w='min(iw,%d)':h='min(ih,%d)':force_original_aspect_ratio=decrease:force_divisible_by=2", level.Width, level.Height)
	}
	picture := []string{fit(levels[0])}
	if f.transfer != "" {
		picture = append(picture,
			"zscale=transferin="+f.transfer+":primariesin=bt2020:matrixin=bt2020nc:transfer=linear:npl=100", "format=gbrpf32le",
			"zscale=primaries=bt709", "tonemap=tonemap=hable:desat=0", "zscale=transfer=bt709:matrix=bt709:range=tv")
	}
	thin := "fps=fps='if(gt(source_fps,0),clip(source_fps,10,30),30)'"
	if missing := f.soundEnd - f.pictureEnd; f.hasSound() && missing > 0 {
		thin += ":eof_action=pass,tpad=stop_mode=clone:stop_duration=" + exactSeconds(missing)
	}
	picture = append(picture, thin, "format=yuv420p")
	line := fmt.Sprintf("[0:%d]%s", f.picture, strings.Join(picture, ","))
	if len(levels) == 1 {
		return line + "[picture0]"
	}
	return line + fmt.Sprintf(",split=2[picture0][large];[large]%s[picture1]", fit(levels[1]))
}

// soundFilters makes the sound for so many files, the last of which is the sound
// alone. It starts at second 0 of the picture, or «صوت فقط» would go on at the
// wrong place. A sound that ends before the picture goes on as silence in the
// levels: they would wait in memory for it, about a gigabyte for each hour.
func soundFilters(f film, files int) string {
	line := fmt.Sprintf("[1:%d]aresample=async=1:first_pts=0,aresample=48000,aformat=channel_layouts=mono,asplit=%d", f.sound, files)
	var silence string
	for index := range files {
		if f.soundEnd < f.pictureEnd && index < files-1 {
			line += fmt.Sprintf("[heard%d]", index)
			silence += fmt.Sprintf(";[heard%d]apad=whole_dur=%s[sound%d]", index, exactSeconds(f.pictureEnd), index)
			continue
		}
		line += fmt.Sprintf("[sound%d]", index)
	}
	return line + silence
}

// exactSeconds is a length as ffmpeg reads it.
func exactSeconds(length time.Duration) string {
	return strconv.FormatFloat(length.Seconds(), 'f', 3, 64)
}

// Transcode prepares a film without telling anybody how far it is.
func (p *FFmpegProcessor) Transcode(ctx context.Context, object ObjectVersion) (TranscodeResult, error) {
	return p.TranscodeWithProgress(ctx, object, nil)
}

// TranscodeWithProgress is one try, from the original to a whole film in the
// public storage. Nobody is told an address here: that is the transaction of
// CompleteTranscode. Its context ends when nothing of the film moves any more,
// so sink hears only of what really moved.
func (p *FFmpegProcessor) TranscodeWithProgress(ctx context.Context, object ObjectVersion, sink ProgressSink) (result TranscodeResult, err error) {
	if !object.valid() || strings.TrimSpace(object.ProcessingOperationID) == "" || object.ExpectedSHA256Hex == "" || object.SizeBytes <= 0 {
		return TranscodeResult{}, fmt.Errorf("%w: it was not recorded whole", ErrOriginalChanged)
	}
	directory, err := os.MkdirTemp("", scratchPrefix)
	if err != nil {
		return TranscodeResult{}, fmt.Errorf("creating a scratch folder: %w", err)
	}
	step := func(name string, work func() error) error {
		began := time.Now()
		err := work()
		if p.observed != nil {
			seen := err
			if cause := context.Cause(ctx); err != nil && cause != nil {
				// Whoever stopped the work knows why. The step only knows that it was stopped.
				seen = cause
			}
			p.observed(FilmStep{AssetVersionID: object.AssetVersionID, Name: name, Took: time.Since(began), Err: seen})
		}
		return err
	}
	defer func() { _ = step("clean_up", func() error { return os.RemoveAll(directory) }) }()

	progress := filmProgress{ctx: ctx, sink: sink}
	var found film
	var made []madeLevel
	var files filmFiles
	prefix := processingOutputPrefix(object.AssetVersionID, object.ProcessingOperationID)
	for _, part := range []struct {
		name string
		work func() error
	}{
		{"fetch", func() error {
			return p.fetch(ctx, object, filepath.Join(directory, originalFile), func(arrived int64) { progress.fetched(arrived, object.SizeBytes) })
		}},
		{"look", func() error {
			found, err = p.look(ctx, directory, originalFile)
			return err
		}},
		{"transcode", func() error {
			for _, level := range levelsOf(found) {
				if err := os.Mkdir(filepath.Join(directory, level.Name), 0o755); err != nil {
					return fmt.Errorf("creating the folder of a level: %w", err)
				}
			}
			return p.run(ctx, directory, filmArguments(found, levelsOf(found)), func(at time.Duration) { progress.prepared(at, found.end()) })
		}},
		{"check", func() error {
			made, files, err = p.check(ctx, directory, found, levelsOf(found))
			return err
		}},
		{"store", func() error {
			return p.storeFilm(ctx, directory, prefix, object.Title, files, progress.stored)
		}},
	} {
		if err := step(part.name, part.work); err != nil {
			return TranscodeResult{}, err
		}
	}

	result = TranscodeResult{
		OutputPrefix: prefix, PublicKey: prefix + "/" + masterFile, TrustedDurationMS: made[0].length.Milliseconds(),
	}
	if found.hasSound() {
		result.SoundKey, result.SoundSizeBytes = prefix+"/"+soundFile, files.soundBytes
	}
	for _, level := range made {
		result.ExpectedRenditions = append(result.ExpectedRenditions, level.Name)
		result.Renditions = append(result.Renditions, Rendition{
			Name: level.Name, StorageObjectKey: prefix + "/" + level.Name + "/" + levelList,
			Width: level.width, Height: level.height,
			BitrateKbps: max(1, level.average/1000), DurationMS: level.length.Milliseconds(),
		})
	}
	return result, nil
}

// storageTries is how often one file is fetched or stored before the try fails.
const storageTries = 3

// again waits before the next try of the storage. It answers false when there
// is none.
func (p *FFmpegProcessor) again(ctx context.Context, try int) bool {
	if try >= storageTries {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(time.Duration(try) * p.pause):
		return true
	}
}

// fetch brings the original into the scratch folder and proves on the way that
// it is the file that was checked. A line that breaks goes on from the byte that
// arrived.
func (p *FFmpegProcessor) fetch(ctx context.Context, object ObjectVersion, to string, moved func(arrived int64)) error {
	file, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("creating the scratch file of an original: %w", err)
	}
	defer file.Close()
	hash := sha256.New()
	var arrived int64
	var full error
	for try := 1; ; try++ {
		err := p.fetchFrom(ctx, object, arrived, func(bytes []byte) error {
			if _, full = file.Write(bytes); full != nil {
				return full
			}
			hash.Write(bytes)
			arrived += int64(len(bytes))
			moved(arrived)
			return nil
		})
		if err == nil {
			break
		}
		if errors.Is(err, storage.ErrObjectGone) {
			return fmt.Errorf("%w: %v", ErrOriginalChanged, err)
		}
		if full != nil || !p.again(ctx, try) {
			return fmt.Errorf("%w: fetching the original, %d of %d bytes: %v", ErrStorageUnavailable, arrived, object.SizeBytes, err)
		}
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("%w: writing the original: %v", ErrStorageUnavailable, err)
	}
	if arrived != object.SizeBytes || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), object.ExpectedSHA256Hex) {
		return ErrOriginalChanged
	}
	return nil
}

func (p *FFmpegProcessor) fetchFrom(ctx context.Context, object ObjectVersion, offset int64, take func([]byte) error) error {
	body, err := p.store.OpenObjectVersion(ctx, object.StorageObjectKey, object.StorageObjectVersion, offset)
	if err != nil {
		return err
	}
	defer body.Close()
	buffer := make([]byte, 256*1024)
	for {
		read, err := body.Read(buffer)
		if read > 0 {
			if err := take(buffer[:read]); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// run is ffmpeg itself. onTime hears the time in the film whenever it went on.
func (p *FFmpegProcessor) run(ctx context.Context, directory string, args []string, onTime func(time.Duration)) error {
	cmd, diagnostics := filmTool(ctx, directory, p.ffmpegPath, args)
	output, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("opening the progress of ffmpeg: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting ffmpeg: %w", err)
	}
	// Read to the end here, so that ffmpeg never waits for a full pipe and the
	// reader is done before Wait closes it.
	last := time.Duration(-1)
	_ = scanFFmpegProgress(output, func(at time.Duration) {
		if at > last {
			last = at
			onTime(at)
		}
	})
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%w: %v", ErrTranscodeFailed, toolError(p.ffmpegPath, err, diagnostics))
	}
	return nil
}

func (p *FFmpegProcessor) verifyExpectedObject(ctx context.Context, object ObjectVersion) error {
	if strings.TrimSpace(object.ExpectedSHA256Hex) == "" {
		return nil
	}
	verifier, ok := p.store.(interface {
		HashObjectVersion(context.Context, string, string) (string, error)
	})
	if !ok {
		return fmt.Errorf("%w: exact source hash verification is unavailable", ErrStorageUnavailable)
	}
	actual, err := verifier.HashObjectVersion(ctx, object.StorageObjectKey, object.StorageObjectVersion)
	if err != nil {
		return fmt.Errorf("%w: hashing exact media object: %v", ErrStorageUnavailable, err)
	}
	if !strings.EqualFold(actual, object.ExpectedSHA256Hex) {
		return fmt.Errorf("%w: exact source checksum changed", ErrStaleScanEvidence)
	}
	return nil
}

// ProbeAudioDuration downloads the exact stored audio version, proves it still
// has the checksum recorded at upload, and reads its duration with ffprobe
// (spec 002, T009). A file ffprobe cannot read as MP3 audio returns
// ErrAudioUnreadable; a storage fault returns ErrStorageUnavailable.
func (p *FFmpegProcessor) ProbeAudioDuration(ctx context.Context, object ObjectVersion) (int, error) {
	if !object.valid() {
		return 0, ErrStaleScanEvidence
	}
	if err := p.verifyExpectedObject(ctx, object); err != nil {
		return 0, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, p.processingTimeout)
	defer cancel()
	localPath, cleanup, err := p.store.DownloadToFileVersion(probeCtx, object.StorageObjectKey, object.StorageObjectVersion)
	if err != nil {
		return 0, fmt.Errorf("%w: downloading exact audio object: %v", ErrStorageUnavailable, err)
	}
	defer cleanup()
	probe, err := p.probe(probeCtx, localPath)
	if err != nil {
		if probeCtx.Err() != nil {
			return 0, classifyProcessorContext(probeCtx, err)
		}
		return 0, fmt.Errorf("%w: %v", ErrAudioUnreadable, err)
	}
	return audioDurationSeconds(probe)
}

// audioDurationSeconds accepts exactly one MP3 audio stream and no video, and
// a positive duration, rounded to the nearest second.
func audioDurationSeconds(probe processorProbe) (int, error) {
	audio := 0
	for _, stream := range probe.Streams {
		switch stream.CodecType {
		case "audio":
			if stream.CodecName != "mp3" {
				return 0, fmt.Errorf("%w: the audio stream is %q, not MP3", ErrAudioUnreadable, stream.CodecName)
			}
			audio++
		case "video":
			// An embedded cover picture is reported as a video stream by
			// ffprobe; it is attached art, not playback, and is allowed.
			if stream.Width <= 0 || stream.Height <= 0 {
				return 0, fmt.Errorf("%w: unexpected video stream", ErrAudioUnreadable)
			}
		}
	}
	if audio != 1 {
		return 0, fmt.Errorf("%w: expected one audio stream, found %d", ErrAudioUnreadable, audio)
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(probe.Format.Duration), 64)
	if err != nil || seconds <= 0 || seconds > 24*60*60 {
		return 0, fmt.Errorf("%w: unreadable duration %q", ErrAudioUnreadable, probe.Format.Duration)
	}
	return int(seconds + 0.5), nil
}

func (p *FFmpegProcessor) probe(ctx context.Context, localPath string) (processorProbe, error) {
	cmd := exec.CommandContext(ctx, p.ffprobePath, "-v", "quiet", "-print_format", "json", "-show_format", "-show_streams", localPath)
	cmd.Env = toolEnvironment()
	diagnostics := cappedBuffer{limit: maxProcessorDiagnosticBytes}
	output := cappedBuffer{limit: maxProbeOutputBytes}
	cmd.Stderr = &diagnostics
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return processorProbe{}, fmt.Errorf("%w: ffprobe failed: %v (%s)", ErrInvalidMedia, err, diagnostics.String())
	}
	if output.omitted > 0 {
		return processorProbe{}, fmt.Errorf("%w: ffprobe output exceeded %d bytes", ErrInvalidMedia, maxProbeOutputBytes)
	}
	var probe processorProbe
	if err := json.Unmarshal(output.data, &probe); err != nil {
		return processorProbe{}, fmt.Errorf("%w: parsing ffprobe output: %v", ErrInvalidMedia, err)
	}
	return probe, nil
}

type processorProbe struct {
	Streams []struct {
		CodecType string `json:"codec_type"`
		CodecName string `json:"codec_name"`
		Width     int    `json:"width"`
		Height    int    `json:"height"`
	} `json:"streams"`
	Format struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

const maxProcessorDiagnosticBytes = 2000
const maxProbeOutputBytes = 1024 * 1024

type cappedBuffer struct {
	data    []byte
	omitted int
	limit   int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	limit := b.limit
	if limit <= 0 {
		limit = maxProcessorDiagnosticBytes
	}
	remaining := limit - len(b.data)
	if remaining > 0 {
		kept := len(p)
		if kept > remaining {
			kept = remaining
		}
		b.data = append(b.data, p[:kept]...)
	}
	if len(p) > remaining {
		b.omitted += len(p) - max(remaining, 0)
	}
	return len(p), nil
}

func (b *cappedBuffer) String() string {
	text := strings.TrimSpace(string(b.data))
	if b.omitted > 0 {
		return fmt.Sprintf("%s [truncated %d bytes]", text, b.omitted)
	}
	return text
}

func classifyProcessorContext(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%w: %v", ErrProcessTimeout, err)
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return context.Canceled
	}
	return err
}

// ProcessingOutputPrefix is the canonical attempt-scoped HLS prefix for one
// (Asset Version, processing operation). It is exported because the worker
// validates completion against exactly this value, so anything constructing a
// TranscodeResult outside this package must derive the prefix here rather than
// rebuild the convention and drift from it.
func ProcessingOutputPrefix(assetVersionID, operationID string) string {
	return processingOutputPrefix(assetVersionID, operationID)
}

func processingOutputPrefix(assetVersionID, operationID string) string {
	sum := sha256.Sum256([]byte(operationID))
	return fmt.Sprintf("media/%s/hls/%x", assetVersionID, sum[:12])
}

func truncateMediaOutput(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return "(truncated)..." + value[len(value)-max:]
}
