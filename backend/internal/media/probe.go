package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What a film may be (spec 005, contracts/media-pipeline.md). The bytes decide,
// never what the browser said about the file.
const (
	filmMaxStreams  = 32
	filmMaxLongSide = 4096
	filmMaxSide     = 2160
	filmMinLength   = time.Second
	filmMaxLength   = 4 * time.Hour
	filmLookLimit   = 60 * time.Second

	// filmDecoders is every decoder that ffmpeg may open for a file from outside,
	// by its exact name: there are no wildcards here, and MP3 is called mp3float.
	filmDecoders = "h264,hevc,mpeg4,prores,aac,mp3float,ac3,eac3,alac," +
		"pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,pcm_s32be,pcm_f32le,pcm_f32be"
)

var (
	filmPictureKinds = []string{"h264", "hevc", "mpeg4", "prores"}
	filmSoundKinds   = []string{
		"aac", "mp3", "ac3", "eac3", "alac",
		"pcm_s16le", "pcm_s16be", "pcm_s24le", "pcm_s24be", "pcm_s32le", "pcm_s32be", "pcm_f32le", "pcm_f32be",
	}
)

// filmFault is a reason that lies in the file itself. Another try ends in the
// same place.
type filmFault struct {
	category failureCategory
	detail   string
}

func (f *filmFault) Error() string { return f.detail }

func fault(category failureCategory, format string, values ...any) error {
	return &filmFault{category: category, detail: fmt.Sprintf(format, values...)}
}

// filmStream is a line of ffprobe about one stream.
type filmStream struct {
	Index        int    `json:"index"`
	CodecType    string `json:"codec_type"`
	CodecName    string `json:"codec_name"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Channels     int    `json:"channels"`
	SampleRate   string `json:"sample_rate"`
	StartTime    string `json:"start_time"`
	Duration     string `json:"duration"`
	PixelFormat  string `json:"pix_fmt"`
	Transfer     string `json:"color_transfer"`
	Primaries    string `json:"color_primaries"`
	Profile      string `json:"profile"`
	Level        int    `json:"level"`
	AvgFrameRate string `json:"avg_frame_rate"`
	Disposition  struct {
		AttachedPicture int `json:"attached_pic"`
	} `json:"disposition"`
	SideData []struct {
		Rotation float64 `json:"rotation"`
	} `json:"side_data_list"`
}

type filmLook struct {
	Streams []filmStream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

// film is what the program decided about a file, the only thing that the run
// of ffmpeg is built from.
type film struct {
	picture int
	sound   int // noSound when the file has no sound stream at all
	// width and height as a person sees them, after turning.
	width, height int
	// Where the two streams end, counted from the film's second 0.
	pictureEnd, soundEnd time.Duration
	// transfer is the kind of HDR, or empty.
	transfer string
}

const noSound = -1

func (f film) hasSound() bool { return f.sound != noSound }

func (f film) end() time.Duration { return max(f.pictureEnd, f.soundEnd) }

// readFilm decides every rule of the contract from the first look. The order of
// the rules is the order in which an admin can do something about them.
func readFilm(look filmLook) (film, error) {
	if len(look.Streams) == 0 || len(look.Streams) > filmMaxStreams {
		return film{}, fault(failureVideoFormat, "the file has %d streams", len(look.Streams))
	}
	var pictures, sounds []filmStream
	for _, stream := range look.Streams {
		switch {
		case stream.CodecType == "video" && stream.Disposition.AttachedPicture == 0:
			pictures = append(pictures, stream)
		case stream.CodecType == "audio":
			sounds = append(sounds, stream)
		}
	}
	if len(pictures) == 0 {
		if len(sounds) == 0 {
			return film{}, fault(failureVideoFormat, "the file has neither picture nor sound")
		}
		return film{}, fault(failureVideoNoPicture, "the file has sound and no picture")
	}
	at := slices.IndexFunc(pictures, func(s filmStream) bool { return slices.Contains(filmPictureKinds, s.CodecName) })
	if at < 0 {
		return film{}, fault(failureVideoFormat, "the picture is %q", pictures[0].CodecName)
	}
	picture := pictures[at]
	found := film{picture: picture.Index, sound: noSound, width: picture.Width, height: picture.Height}
	for _, side := range picture.SideData {
		if int(math.Abs(math.Round(side.Rotation)))%180 == 90 {
			found.width, found.height = found.height, found.width
			break
		}
	}
	if found.width <= 0 || found.height <= 0 {
		return film{}, fault(failureVideoFormat, "the picture has no size")
	}
	if max(found.width, found.height) > filmMaxLongSide || min(found.width, found.height) > filmMaxSide {
		return film{}, fault(failureVideoTooBig, "the picture has %d x %d pixels", found.width, found.height)
	}

	if len(sounds) > 0 {
		at := slices.IndexFunc(sounds, func(s filmStream) bool {
			rate, err := strconv.Atoi(s.SampleRate)
			return slices.Contains(filmSoundKinds, s.CodecName) && s.Channels > 0 && err == nil && rate > 0 && seconds(s.Duration) > 0
		})
		if at < 0 {
			return film{}, fault(failureVideoSound, "none of %d sound streams can be read, the first is %q", len(sounds), sounds[0].CodecName)
		}
		found.sound = sounds[at].Index
		found.soundEnd = seconds(sounds[at].Duration) + seconds(sounds[at].StartTime)
	}

	// Second 0 is where ffmpeg begins to count: the first start of all pictures
	// and sounds, also of those that are left out. A film without sound has
	// nothing before its first picture.
	length := seconds(picture.Duration)
	found.pictureEnd = length
	if found.hasSound() {
		zero := time.Duration(math.MaxInt64)
		for _, stream := range slices.Concat(pictures, sounds) {
			zero = min(zero, seconds(stream.StartTime))
		}
		found.pictureEnd += seconds(picture.StartTime) - zero
		found.soundEnd -= zero
	}
	if length <= 0 || found.end() <= filmMinLength {
		return film{}, fault(failureVideoFormat, "the film lasts %s", found.end())
	}
	if found.end() > filmMaxLength {
		return film{}, fault(failureVideoTooLong, "the film lasts %s", found.end())
	}
	return found, nil
}

// seconds reads a time of ffprobe. What is missing or no number counts as 0: a
// film in fragments gives no start for any stream.
func seconds(text string) time.Duration {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(value) || math.Abs(value) > 1e9 {
		return 0
	}
	return time.Duration(math.Round(value * float64(time.Second)))
}

// readColours takes from the second look what decides whether the colours have
// to be converted. A film that has the colours of HDR without saying which kind
// is treated as an iPhone's.
func (f *film) readColours(look filmLook) error {
	if len(look.Streams) != 1 || look.Streams[0].PixelFormat == "" || look.Streams[0].PixelFormat == "unknown" {
		return fault(failureVideoFormat, "the picture cannot be read")
	}
	const iPhone = "arib-std-b67"
	switch stream := look.Streams[0]; {
	case stream.Transfer == "smpte2084", stream.Transfer == iPhone:
		f.transfer = stream.Transfer
	case stream.Primaries == "bt2020" && (stream.Transfer == "" || stream.Transfer == "unknown"):
		f.transfer = iPhone
	}
	return nil
}

// lookAtStreams is the first look: everything that is in the file, from its
// head. Without a list of decoders, because with one ffprobe gives up on the
// whole file for one line of subtitles.
func lookAtStreams(name string) []string {
	return []string{
		"-v", "error", "-protocol_whitelist", "file", "-f", "mov", "-nofind_stream_info",
		"-print_format", "json",
		"-show_entries", "stream=index,codec_type,codec_name,width,height,channels,sample_rate,start_time,duration" +
			":stream_disposition=attached_pic:stream_side_data=rotation",
		"-i", name,
	}
}

// fromOutside is what stands before a file from outside for every program that
// opens a decoder on purpose.
func fromOutside() []string {
	return []string{
		"-protocol_whitelist", "file", "-codec_whitelist", filmDecoders,
		"-max_pixels", strconv.Itoa(filmMaxLongSide * filmMaxSide), "-f", "mov",
	}
}

// copyOnePacket and lookAtColours are the second look. One packet and not one
// second, because in a film whose picture begins late the first second has no
// picture; a MOV, because an MP4 cannot hold ProRes.
func copyOnePacket(name string, picture int, to string) []string {
	return slices.Concat(
		[]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, fromOutside(),
		[]string{"-i", name, "-map", fmt.Sprintf("0:%d", picture), "-c", "copy", "-frames:v", "1", "-map_metadata", "-1", "-f", "mov", to},
	)
}

func lookAtColours(name string) []string {
	return slices.Concat([]string{"-v", "error"}, fromOutside(), []string{
		"-print_format", "json", "-show_entries", "stream=index,codec_type,codec_name,pix_fmt,color_transfer,color_primaries", "-i", name,
	})
}

// diskFull is how ffmpeg says that there was no room for the packet. That lies
// in the server and not in the film.
const diskFull = "No space left on device"

// look finds out what a film is. Both looks together get a minute: the head of
// a file is read in less than a second.
func (p *FFmpegProcessor) look(ctx context.Context, directory, name string) (film, error) {
	limited, cancel := context.WithTimeout(ctx, filmLookLimit)
	defer cancel()
	unreadable := func(err error) error {
		if ctx.Err() != nil {
			return err
		}
		if strings.Contains(err.Error(), diskFull) {
			return fmt.Errorf("%w: looking at a film: %v", ErrStorageUnavailable, err)
		}
		return fault(failureVideoFormat, "%v", err)
	}
	streams, err := p.ask(limited, directory, lookAtStreams(name))
	if err != nil {
		return film{}, unreadable(err)
	}
	found, err := readFilm(streams)
	if err != nil {
		return film{}, err
	}
	const packet = "packet.mov"
	defer os.Remove(filepath.Join(directory, packet))
	if err := p.tool(limited, directory, p.ffmpegPath, copyOnePacket(name, found.picture, packet), nil); err != nil {
		return film{}, unreadable(err)
	}
	colours, err := p.ask(limited, directory, lookAtColours(packet))
	if err != nil {
		return film{}, unreadable(err)
	}
	return found, found.readColours(colours)
}

// ask runs ffprobe and reads its answer.
func (p *FFmpegProcessor) ask(ctx context.Context, directory string, args []string) (filmLook, error) {
	output := cappedBuffer{limit: maxProbeOutputBytes}
	if err := p.tool(ctx, directory, p.ffprobePath, args, &output); err != nil {
		return filmLook{}, err
	}
	if output.omitted > 0 {
		return filmLook{}, fmt.Errorf("ffprobe answered with more than %d bytes", maxProbeOutputBytes)
	}
	var look filmLook
	if err := json.Unmarshal(output.data, &look); err != nil {
		return filmLook{}, fmt.Errorf("reading the answer of ffprobe: %w", err)
	}
	return look, nil
}

// tool runs ffmpeg or ffprobe in the scratch folder, behind everything else on
// the machine. Nothing of the worker's environment goes with it but the path
// (research R15).
func (p *FFmpegProcessor) tool(ctx context.Context, directory, program string, args []string, output *cappedBuffer) error {
	cmd, diagnostics := filmTool(ctx, directory, program, args)
	if output != nil {
		cmd.Stdout = output
	}
	if err := cmd.Run(); err != nil {
		return toolError(program, err, diagnostics)
	}
	return nil
}

func filmTool(ctx context.Context, directory, program string, args []string) (*exec.Cmd, *cappedBuffer) {
	cmd := exec.CommandContext(ctx, "nice", append([]string{"-n", "10", program}, args...)...)
	cmd.Dir = directory
	cmd.Env = toolEnvironment()
	diagnostics := &cappedBuffer{limit: maxProcessorDiagnosticBytes}
	cmd.Stderr = diagnostics
	return cmd, diagnostics
}

func toolEnvironment() []string { return []string{"PATH=" + os.Getenv("PATH")} }

func toolError(program string, err error, diagnostics *cappedBuffer) error {
	return errors.New(strings.TrimSpace(fmt.Sprintf("%s: %v %s", filepath.Base(program), err, diagnostics)))
}
