//go:build integration

package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/media/mediatest"
)

// Films for the tests are drawn and sung by ffmpeg itself (BR-C8): moving
// figures and one tone.
const (
	figures = "testsrc2=size=1920x1080:rate=30"
	small   = "testsrc2=size=320x180:rate=10"
	tone    = "sine=frequency=440:sample_rate=48000"
)

var h264 = []string{"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p"}

// drawFilm runs ffmpeg in a folder of its own and returns the file at name.
func drawFilm(t *testing.T, name string, args ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	command := exec.Command("ffmpeg", append(append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y"}, args...), path)...)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("drawing %s: %v\n%s", name, err, output)
	}
	return path
}

func drawn(source string) []string { return []string{"-f", "lavfi", "-i", source} }

func arguments(groups ...[]string) []string {
	var all []string
	for _, group := range groups {
		all = append(all, group...)
	}
	return all
}

// plainFilm has a picture and a sound of this many seconds.
func plainFilm(t *testing.T, picture string, seconds float64, more ...string) string {
	t.Helper()
	length := strconv.FormatFloat(seconds, 'f', 3, 64)
	return drawFilm(t, "film.mp4", arguments(drawn(picture), drawn(tone), []string{"-t", length}, h264, []string{"-c:a", "aac"}, more)...)
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

// editBox gives every box of an MP4 at path ("moov/trak/mdia") to edit and puts
// the answer in its place. "trak:0" is the first one alone. The sizes of the
// boxes around it are corrected; the pieces of ffmpeg's films lie before moov,
// so their places stay true.
func editBox(t *testing.T, film []byte, path string, edit func([]byte) []byte) []byte {
	t.Helper()
	edited := 0
	var walk func(content []byte, steps []string) []byte
	walk = func(content []byte, steps []string) []byte {
		if len(steps) == 0 {
			edited++
			return edit(bytes.Clone(content))
		}
		name, only, chosen := strings.Cut(steps[0], ":")
		var out []byte
		seen := 0
		for len(content) >= 8 {
			size := int(binary.BigEndian.Uint32(content))
			if size < 8 || size > len(content) {
				t.Fatalf("a box of %d bytes in %d", size, len(content))
			}
			inside := content[8:size]
			if string(content[4:8]) == name {
				if !chosen || strconv.Itoa(seen) == only {
					inside = walk(inside, steps[1:])
				}
				seen++
			}
			out = binary.BigEndian.AppendUint32(out, uint32(len(inside)+8))
			out = append(append(out, content[4:8]...), inside...)
			content = content[size:]
		}
		return append(out, content...)
	}
	result := walk(film, strings.Split(path, "/"))
	if edited == 0 {
		t.Fatalf("the film has no box %s", path)
	}
	return result
}

// studio prepares films with the ffmpeg of the machine and a storage in memory.
type studio struct {
	*FFmpegProcessor
	files *mediatest.Storage
}

func newStudio(t *testing.T) *studio {
	t.Helper()
	files := mediatest.New()
	processor, err := NewFFmpegProcessor(files, "ffmpeg", "ffprobe", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return &studio{FFmpegProcessor: processor, files: files}
}

func (s *studio) film(content []byte) ObjectVersion {
	sum := sha256.Sum256(content)
	object := ObjectVersion{
		AssetVersionID: uuid.NewString(), ProcessingOperationID: uuid.NewString(), Title: "درس تجريبي",
		ExpectedSHA256Hex: hex.EncodeToString(sum[:]), SizeBytes: int64(len(content)),
	}
	object.StorageObjectKey = "quarantine/" + object.AssetVersionID
	object.StorageObjectVersion = s.files.PutPrivate(object.StorageObjectKey, content)
	return object
}

func (s *studio) prepare(content []byte) (TranscodeResult, error) {
	return s.Transcode(context.Background(), s.film(content))
}

// published writes the folder of a film to the disk, as a visitor could.
func (s *studio) published(t *testing.T, result TranscodeResult) string {
	t.Helper()
	directory := t.TempDir()
	for _, key := range s.files.PublicFiles() {
		name, ours := strings.CutPrefix(key, result.OutputPrefix+"/")
		if !ours {
			continue
		}
		content, _ := s.files.PublicFile(key)
		path := filepath.Join(directory, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return directory
}

// asked is an answer of ffprobe, one line for each thing.
func asked(t *testing.T, args ...string) []string {
	t.Helper()
	output, err := exec.Command("ffprobe", append([]string{"-v", "error", "-of", "csv=p=0"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe %v: %v\n%s", args, err, output)
	}
	return strings.Fields(string(output))
}
