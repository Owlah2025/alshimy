package media

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// A recorded answer (spec 006, research R8). The upload is a private file, and so
// is everything that is made of it: whoever may hear the answer gets it through
// the API. Both files are made anew, so nothing that came from outside is ever
// given out as it came.
const (
	voiceForBrowsers = "answer.mp3"
	voiceForTelegram = "answer.ogg"

	voiceMaxLength = 10 * time.Minute
	// voiceForgiven is for somebody who stops at ten minutes and is a little late.
	voiceForgiven  = 3 * time.Second
	voiceMinLength = 500 * time.Millisecond
	// voiceReadLimit is a little more than what is allowed: what is longer is seen
	// to be longer and refused, and is not made shorter behind the sheikh's back.
	voiceReadLimit = voiceMaxLength + 5*time.Second

	// voiceSilence is 60 dB below the loudest that a file can hold. A microphone
	// that is switched off gives a file that looks right (FR-020).
	voiceSilence = 33

	// voiceDecoders is every decoder that ffmpeg may open for a recording.
	voiceDecoders = "aac,alac,opus,libopus,mp3float"
)

var voiceSoundKinds = []string{"aac", "alac", "opus", "mp3"}

// Recording is a prepared answer in the private storage.
type Recording struct {
	// Folder ends in a slash and holds both files.
	Folder      string
	DurationSec int
}

// VoiceMaker prepares recorded answers, and deletes a folder that no recording
// came to use.
type VoiceMaker interface {
	MakeVoice(ctx context.Context, object ObjectVersion) (Recording, error)
	DropVoice(ctx context.Context, folder string) error
}

// voice is what the first look finds: the reader for these bytes and the one
// stream with the sound.
type voice struct {
	reader string
	sound  int
}

// voicesOf is the folder of everything that was ever made of one upload.
func voicesOf(assetVersionID string) string { return "voice/" + assetVersionID + "/" }

func newVoiceFolder(assetVersionID string) string {
	var name [12]byte
	_, _ = rand.Read(name[:]) // It never fails (crypto/rand).
	return voicesOf(assetVersionID) + hex.EncodeToString(name[:]) + "/"
}

// MakeVoice makes the two files of a recording. A reason that lies in the
// recording itself is a filmFault with one of the VOICE words.
func (p *FFmpegProcessor) MakeVoice(ctx context.Context, object ObjectVersion) (made Recording, err error) {
	if !object.valid() || object.ExpectedSHA256Hex == "" || object.SizeBytes <= 0 {
		return Recording{}, fmt.Errorf("%w: it was not recorded whole", ErrOriginalChanged)
	}
	directory, err := os.MkdirTemp("", scratchPrefix)
	if err != nil {
		return Recording{}, fmt.Errorf("creating a scratch folder: %w", err)
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	if err := p.fetch(ctx, object, filepath.Join(directory, originalFile), func(int64) {}); err != nil {
		return Recording{}, err
	}
	found, err := p.lookAtVoice(ctx, directory)
	if err != nil {
		return Recording{}, err
	}
	if err := p.speak(ctx, directory, found); err != nil {
		return Recording{}, err
	}
	length, err := p.checkVoice(ctx, directory)
	if err != nil {
		return Recording{}, err
	}
	folder := newVoiceFolder(object.AssetVersionID)
	if err := p.storeVoice(ctx, directory, folder); err != nil {
		// The next try has a folder of its own, and the folder of the whole upload
		// goes with the recording. This only saves the room until then.
		_ = p.DropVoice(context.WithoutCancel(ctx), folder)
		return Recording{}, err
	}
	return Recording{Folder: folder, DurationSec: int(length.Round(time.Second) / time.Second)}, nil
}

// DropVoice deletes one folder of a recording.
func (p *FFmpegProcessor) DropVoice(ctx context.Context, folder string) error {
	limited, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	return p.store.DeletePrefix(limited, folder)
}

// voiceReader names the reader for the first bytes of a recording. ffmpeg is
// never left to guess: a text that is a list of addresses would be one.
func voiceReader(head []byte) string {
	switch {
	case fileTypeBrand(head) != "":
		return "mov"
	case hasWebMFileTypeHeader(head):
		return "matroska"
	case strings.HasPrefix(string(head), "OggS"):
		return "ogg"
	case strings.HasPrefix(string(head), "ID3"), isMP3FrameHeader(head):
		return "mp3"
	default:
		return ""
	}
}

func (p *FFmpegProcessor) lookAtVoice(ctx context.Context, directory string) (voice, error) {
	head, err := firstBytes(filepath.Join(directory, originalFile), maxTypeProbeBytes)
	if err != nil {
		return voice{}, err
	}
	found := voice{reader: voiceReader(head)}
	if found.reader == "" {
		return voice{}, fault(failureVoiceFormat, "the file is no recording")
	}
	limited, cancel := context.WithTimeout(ctx, filmLookLimit)
	defer cancel()
	look, err := p.ask(limited, directory, lookAtVoice(found.reader))
	if err != nil {
		return voice{}, voiceError(ctx, err)
	}
	found.sound, err = soundOf(look)
	return found, err
}

func firstBytes(path string, count int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("opening a recording: %w", err)
	}
	defer file.Close()
	head := make([]byte, count)
	read, _ := file.Read(head)
	return head[:read], nil
}

// lookAtVoice asks what is in the file, without a list of decoders: with one
// ffprobe gives up on an MP3 that has a cover (research R8).
func lookAtVoice(reader string) []string {
	return []string{
		"-v", "error", "-protocol_whitelist", "file", "-f", reader, "-nofind_stream_info", "-print_format", "json",
		"-show_entries", "stream=index,codec_type,codec_name:stream_disposition=attached_pic", "-i", originalFile,
	}
}

// soundOf finds the one sound of a recording. A film is no recording, even with a
// sound: somebody chose the wrong file. The cover of an MP3 is not a film.
func soundOf(look filmLook) (int, error) {
	sounds := []int{}
	for _, stream := range look.Streams {
		switch {
		case stream.CodecType == "audio":
			if !slices.Contains(voiceSoundKinds, stream.CodecName) {
				return 0, fault(failureVoiceFormat, "the sound is %q", stream.CodecName)
			}
			sounds = append(sounds, stream.Index)
		case stream.CodecType == "video" && stream.Disposition.AttachedPicture == 0:
			return 0, fault(failureVoiceFormat, "the file is a film")
		}
	}
	if len(sounds) != 1 {
		return 0, fault(failureVoiceFormat, "the file has %d sounds", len(sounds))
	}
	return sounds[0], nil
}

// voiceArguments is the one run of ffmpeg. What a telephone or a person wrote
// beside the sound (a title, a place, the names of chapters) is taken off at each
// output: given once, it does nothing for the second. The sound itself is not
// touched. The third output is only listened to here.
func voiceArguments(found voice) []string {
	limit := strconv.FormatFloat(voiceReadLimit.Seconds(), 'f', 0, 64)
	output := func(more ...string) []string {
		return append([]string{
			"-map", fmt.Sprintf("0:%d", found.sound), "-map_metadata", "-1", "-map_chapters", "-1", "-t", limit, "-ac", "1",
		}, more...)
	}
	return slices.Concat(
		[]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
			"-protocol_whitelist", "file", "-codec_whitelist", voiceDecoders, "-f", found.reader, "-i", originalFile},
		output("-c:a", "libmp3lame", "-b:a", "64k", "-f", "mp3", voiceForBrowsers),
		output("-c:a", "libopus", "-b:a", "32k", "-f", "ogg", voiceForTelegram),
		output("-c:a", "pcm_s16le", "-f", "s16le", "pipe:1"),
	)
}

// speak runs ffmpeg and listens to what comes out.
func (p *FFmpegProcessor) speak(ctx context.Context, directory string, found voice) error {
	cmd, diagnostics := filmTool(ctx, directory, p.ffmpegPath, voiceArguments(found))
	var heard loudest
	cmd.Stdout = &heard
	if err := cmd.Run(); err != nil {
		var ended *exec.ExitError
		failed := toolError(p.ffmpegPath, err, diagnostics)
		if !errors.As(err, &ended) || !ended.Exited() {
			// It was not there, or somebody ended it. That lies in the server.
			return fmt.Errorf("%w: %v", ErrTranscodeFailed, failed)
		}
		return voiceError(ctx, failed)
	}
	if heard.peak < voiceSilence {
		return fault(failureVoiceSilent, "the loudest place is %d of 32768", heard.peak)
	}
	return nil
}

// voiceError tells a recording that cannot be read from a server that cannot
// read it.
func voiceError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	if strings.Contains(err.Error(), diskFull) {
		return fmt.Errorf("%w: preparing a recording: %v", ErrStorageUnavailable, err)
	}
	return fault(failureVoiceFormat, "%v", err)
}

// loudest hears a sound of 16 bits and keeps its loudest place.
type loudest struct {
	peak int
	// half is the first byte of a value whose second one is still to come.
	half []byte
}

func (l *loudest) Write(sound []byte) (int, error) {
	count := len(sound)
	if len(l.half) == 1 && count > 0 {
		l.hear([]byte{l.half[0], sound[0]})
		l.half, sound = nil, sound[1:]
	}
	even := len(sound) &^ 1
	for at := 0; at < even; at += 2 {
		l.hear(sound[at : at+2])
	}
	if even < len(sound) {
		l.half = []byte{sound[even]}
	}
	return count, nil
}

func (l *loudest) hear(value []byte) {
	level := int(int16(binary.LittleEndian.Uint16(value)))
	l.peak = max(l.peak, level, -level)
}

// checkVoice measures both files. The length comes from here and never from the
// recording: one from a browser does not know its own.
func (p *FFmpegProcessor) checkVoice(ctx context.Context, directory string) (time.Duration, error) {
	var length time.Duration
	for _, file := range []struct{ name, reader string }{{voiceForTelegram, "ogg"}, {voiceForBrowsers, "mp3"}} {
		look, err := p.ask(ctx, directory, []string{
			"-v", "error", "-protocol_whitelist", "file", "-f", file.reader, "-print_format", "json",
			"-show_entries", "stream=codec_type:format=duration", "-i", file.name,
		})
		if err != nil {
			return 0, voiceError(ctx, err)
		}
		length = seconds(look.Format.Duration)
		if length > voiceMaxLength+voiceForgiven {
			return 0, fault(failureVoiceTooLong, "the recording has more than ten minutes")
		}
		if length < voiceMinLength {
			return 0, fault(failureVoiceFormat, "the recording lasts %s", length)
		}
	}
	return length, nil
}

func (p *FFmpegProcessor) storeVoice(ctx context.Context, directory, folder string) error {
	for _, file := range []struct{ name, contentType string }{{voiceForBrowsers, "audio/mpeg"}, {voiceForTelegram, "audio/ogg"}} {
		content, err := os.ReadFile(filepath.Join(directory, file.name))
		if err != nil {
			return fmt.Errorf("reading a prepared recording: %w", err)
		}
		for try := 1; ; try++ {
			err := p.store.PutObject(ctx, folder+file.name, content, file.contentType)
			if err == nil {
				break
			}
			if !p.again(ctx, try) {
				return fmt.Errorf("%w: storing a recording: %v", ErrStorageUnavailable, err)
			}
		}
	}
	return nil
}

// prepareVoice is the publish step of a recording. Nothing of it becomes public.
func (w *Worker) prepareVoice(ctx context.Context, target publishTarget, object ObjectVersion, finalAttempt bool) error {
	if w.voices == nil {
		return w.publishFailure(ctx, target, object.AssetVersionID, finalAttempt,
			fmt.Errorf("%w: nothing here prepares recordings", errPublishTransient))
	}
	made, err := w.voices.MakeVoice(ctx, object)
	var ofTheFile *filmFault
	switch {
	case errors.As(err, &ofTheFile), errors.Is(err, ErrOriginalChanged):
		return w.recordPublishFailure(ctx, target, object.AssetVersionID, string(processingFailureCategory(err)), err)
	case err != nil:
		return w.publishFailure(ctx, target, object.AssetVersionID, finalAttempt, fmt.Errorf("%w: %v", errPublishTransient, err))
	}
	used, err := w.recordVoice(ctx, target, object.AssetVersionID, made)
	if err != nil || !used {
		// Another delivery was first, or the recording was taken out of use.
		err = errors.Join(err, w.voices.DropVoice(context.WithoutCancel(ctx), made.Folder))
	}
	return err
}

func (w *Worker) recordVoice(ctx context.Context, target publishTarget, assetVersionID string, made Recording) (used bool, err error) {
	err = pgx.BeginFunc(ctx, w.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE media_asset_versions v
			   SET voice_folder = $1, duration_sec = $2, state = 'READY', last_failure_category = NULL
			 WHERE v.id = $3::uuid AND v.state IN ('VALIDATED', 'SCAN_PASSED')
			   AND EXISTS (SELECT 1 FROM media_assets a WHERE a.id = v.logical_asset_id AND a.retired_at IS NULL)
		`, made.Folder, made.DurationSec, assetVersionID)
		if err != nil {
			return fmt.Errorf("recording a prepared recording: %w", err)
		}
		if tag.RowsAffected() != 1 {
			return nil
		}
		used = true
		return appendMediaAudit(ctx, tx, target.ownerID, "ADMIN", "MEDIA_VOICE_PREPARED", assetVersionID,
			"The two private files of a recording were made", map[string]any{
				"state": string(StateReady), "kind": string(target.kind), "duration_sec": made.DurationSec,
			})
	})
	return used, err
}
