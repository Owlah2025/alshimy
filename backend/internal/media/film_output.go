package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// madeLevel is a level as it came out, measured from its files.
type madeLevel struct {
	filmLevel
	pieces []string
	bytes  int64
	length time.Duration
	// peak is the largest piece divided by its length, average all pieces
	// divided by the length of the level, both in bits a second.
	peak, average int
	width, height int
	codecs        string
	rate          string
}

// filmFiles are the files of a film in the order in which they are stored: the
// list of levels last, so that nothing can lead to a file that is not there.
type filmFiles struct {
	pieces, lists []string
	sound         string
	soundBytes    int64
}

// check looks at what ffmpeg made before anything is stored. ffmpeg ends without
// an error for a film that was cut off, so the lengths decide. A level lasts as
// long as the later of its two streams, and the sound file as long as the sound.
// Only what is missing between the two ends is filled up, so a stream that lost
// a part is still too short.
func (p *FFmpegProcessor) check(ctx context.Context, directory string, f film, levels []filmLevel) ([]madeLevel, filmFiles, error) {
	var made []madeLevel
	var files filmFiles
	for _, level := range levels {
		one, err := p.checkLevel(ctx, directory, level, f.hasSound())
		if err != nil {
			return nil, filmFiles{}, err
		}
		if !sameLength(one.length, f.end()) {
			return nil, filmFiles{}, fault(failureVideoFormat, "the film ends after %s and says %s", one.length, f.end())
		}
		made = append(made, one)
		files.pieces = append(files.pieces, one.pieces...)
		files.lists = append(files.lists, level.Name+"/"+levelList)
	}
	if f.hasSound() {
		size, length, err := p.checkSound(ctx, directory)
		if err != nil {
			return nil, filmFiles{}, err
		}
		if !sameLength(length, f.soundEnd) {
			return nil, filmFiles{}, fault(failureVideoSound, "the sound ends after %s and says %s", length, f.soundEnd)
		}
		files.sound, files.soundBytes = soundFile, size
	}
	if err := os.WriteFile(filepath.Join(directory, masterFile), []byte(master(made)), 0o644); err != nil {
		return nil, filmFiles{}, fmt.Errorf("writing the list of levels: %w", err)
	}
	return made, files, nil
}

// sameLength allows 2 seconds or 1%, the smaller of the two, and never less than
// 0.2 seconds, because sound comes in whole blocks.
func sameLength(got, want time.Duration) bool {
	allowed := max(200*time.Millisecond, min(2*time.Second, want/100))
	return (got - want).Abs() <= allowed
}

func (p *FFmpegProcessor) checkLevel(ctx context.Context, directory string, level filmLevel, sound bool) (madeLevel, error) {
	made := madeLevel{filmLevel: level}
	list, err := os.ReadFile(filepath.Join(directory, level.Name, levelList))
	if err != nil {
		return made, fmt.Errorf("%w: level %s has no list: %v", ErrTranscodeFailed, level.Name, err)
	}
	lengths, err := readLevelList(string(list))
	if err != nil {
		return made, fmt.Errorf("%w: level %s: %v", ErrTranscodeFailed, level.Name, err)
	}
	var largest int64
	for _, piece := range lengths {
		info, err := os.Lstat(filepath.Join(directory, level.Name, piece.name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return made, fmt.Errorf("%w: piece %s of level %s is missing or empty", ErrTranscodeFailed, piece.name, level.Name)
		}
		made.pieces = append(made.pieces, level.Name+"/"+piece.name)
		made.bytes += info.Size()
		made.length += piece.length
		if info.Size() > largest {
			largest, made.peak = info.Size(), bitsASecond(info.Size(), piece.length)
		}
	}
	made.average = bitsASecond(made.bytes, made.length)
	made.peak = max(made.peak, made.average)

	first := made.pieces[0]
	look, err := p.ask(ctx, directory, []string{
		"-v", "error", "-protocol_whitelist", "file", "-f", "mpegts", "-print_format", "json",
		"-show_entries", "stream=index,codec_type,codec_name,width,height,avg_frame_rate", "-i", first,
	})
	if err != nil {
		return made, fmt.Errorf("%w: reading a piece of level %s: %v", ErrTranscodeFailed, level.Name, err)
	}
	picture := slices.IndexFunc(look.Streams, func(s filmStream) bool { return s.CodecType == "video" && s.Width > 0 && s.Height > 0 })
	if picture < 0 {
		return made, fault(failureVideoFormat, "level %s has no picture", level.Name)
	}
	made.width, made.height = look.Streams[picture].Width, look.Streams[picture].Height
	made.rate = frameRate(look.Streams[picture].AvgFrameRate)
	if made.codecs, err = pictureCodec(filepath.Join(directory, first)); err != nil {
		return made, fmt.Errorf("%w: level %s: %v", ErrTranscodeFailed, level.Name, err)
	}
	if sound {
		made.codecs += ",mp4a.40.2"
	}
	return made, nil
}

func bitsASecond(size int64, length time.Duration) int {
	if length <= 0 {
		return 0
	}
	return int(math.Ceil(float64(size) * 8 / length.Seconds()))
}

type listedPiece struct {
	name   string
	length time.Duration
}

// readLevelList takes only a closed list whose lines name files right beside it.
func readLevelList(list string) ([]listedPiece, error) {
	var pieces []listedPiece
	var length time.Duration
	closed := false
	for line := range strings.Lines(list) {
		line = strings.TrimSpace(line)
		switch {
		case line == "#EXT-X-ENDLIST":
			closed = true
		case strings.HasPrefix(line, "#EXTINF:"):
			text, _, _ := strings.Cut(strings.TrimPrefix(line, "#EXTINF:"), ",")
			length = seconds(text)
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.ContainsAny(line, `/\:?`) || strings.HasPrefix(line, "."):
			return nil, errors.New("the list names a file somewhere else")
		default:
			pieces = append(pieces, listedPiece{name: line, length: length})
			length = 0
		}
	}
	if !closed || len(pieces) == 0 {
		return nil, fmt.Errorf("the list has %d pieces and is closed: %t", len(pieces), closed)
	}
	return pieces, nil
}

func (p *FFmpegProcessor) checkSound(ctx context.Context, directory string) (int64, time.Duration, error) {
	info, err := os.Lstat(filepath.Join(directory, soundFile))
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, 0, fault(failureVideoSound, "no sound came out")
	}
	look, err := p.ask(ctx, directory, []string{
		"-v", "error", "-protocol_whitelist", "file", "-f", "mp3", "-print_format", "json",
		"-show_entries", "stream=codec_type:format=duration", "-i", soundFile,
	})
	if err != nil {
		if ctx.Err() != nil {
			return 0, 0, err
		}
		return 0, 0, fault(failureVideoSound, "the sound cannot be read: %v", err)
	}
	return info.Size(), seconds(look.Format.Duration), nil
}

// pictureCodec reads the name of the picture's kind, "avc1.4d401f", from the
// head of the stream in the first packet of a piece.
func pictureCodec(piece string) (string, error) {
	file, err := os.Open(piece)
	if err != nil {
		return "", err
	}
	defer file.Close()
	start := make([]byte, 64*1024)
	read, _ := file.Read(start)
	head := []byte{0, 0, 1, 0x67}
	at := bytes.Index(start[:read], head)
	if at < 0 || at+len(head)+3 > read {
		return "", errors.New("a piece begins without the head of its picture")
	}
	return fmt.Sprintf("avc1.%x", start[at+len(head):at+len(head)+3]), nil
}

// frameRate is "30.000" for "30/1", and empty when ffprobe does not know.
func frameRate(text string) string {
	above, below, _ := strings.Cut(text, "/")
	a, errA := strconv.ParseFloat(above, 64)
	b, errB := strconv.ParseFloat(below, 64)
	if errA != nil || errB != nil || a <= 0 || b <= 0 {
		return ""
	}
	return strconv.FormatFloat(a/b, 'f', 3, 64)
}

// master is the list of levels, the smallest first: a player that knows nothing
// about the line yet begins with the first.
func master(made []madeLevel) string {
	var list strings.Builder
	list.WriteString("#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	for _, level := range slices.Backward(made) {
		fmt.Fprintf(&list, "#EXT-X-STREAM-INF:BANDWIDTH=%d,AVERAGE-BANDWIDTH=%d,CODECS=%q,RESOLUTION=%dx%d",
			level.peak, level.average, level.codecs, level.width, level.height)
		if level.rate != "" {
			list.WriteString(",FRAME-RATE=" + level.rate)
		}
		fmt.Fprintf(&list, "\n%s/%s\n", level.Name, levelList)
	}
	return list.String()
}

// filmStorePlaces is how many files go to the storage at the same time.
const filmStorePlaces = 4

// storeFilm writes a film into its folder: the pieces, then the lists of the
// levels, then the sound, and the list of levels last.
func (p *FFmpegProcessor) storeFilm(ctx context.Context, directory, prefix, title string, files filmFiles, moved func(done, of int)) error {
	groups := [][]string{files.pieces, files.lists}
	if files.sound != "" {
		groups = append(groups, []string{files.sound})
	}
	groups = append(groups, []string{masterFile})
	of := len(slices.Concat(groups...))
	var done int
	var mu sync.Mutex
	for _, group := range groups {
		if err := each(ctx, group, filmStorePlaces, func(ctx context.Context, name string) error {
			if err := p.storeFile(ctx, prefix+"/"+name, filepath.Join(directory, name), title); err != nil {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			done++
			moved(done, of)
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

func (p *FFmpegProcessor) storeFile(ctx context.Context, key, path, title string) error {
	for try := 1; ; try++ {
		err := p.store.PutPublicFile(ctx, key, path, title)
		if err == nil {
			return nil
		}
		if !p.again(ctx, try) {
			return fmt.Errorf("%w: storing a file of a film: %v", ErrStorageUnavailable, err)
		}
	}
}

// each does work for every name, a few at a time, and stops with the first error.
func each(ctx context.Context, names []string, places int, work func(context.Context, string) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	next := make(chan string)
	var workers sync.WaitGroup
	for range min(places, len(names)) {
		workers.Go(func() {
			for name := range next {
				if err := work(ctx, name); err != nil {
					stop(err)
				}
			}
		})
	}
	for _, name := range names {
		select {
		case next <- name:
		case <-ctx.Done():
		}
	}
	close(next)
	workers.Wait()
	return context.Cause(ctx)
}
