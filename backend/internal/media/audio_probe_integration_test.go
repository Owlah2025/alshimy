//go:build integration

package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fileProcessingStore serves testdata files as exact object versions, so the
// real ffprobe can read them.
type fileProcessingStore struct{}

func (fileProcessingStore) DownloadToFileVersion(_ context.Context, key, _ string) (string, func(), error) {
	path, err := filepath.Abs(filepath.Join("testdata", key))
	if err != nil {
		return "", nil, err
	}
	if _, err := os.Stat(path); err != nil {
		return "", nil, err
	}
	return path, func() {}, nil
}
func (fileProcessingStore) PutObject(context.Context, string, []byte, string) error { return nil }
func (fileProcessingStore) HeadObject(context.Context, string) (int64, bool, error) {
	return 0, false, nil
}
func (fileProcessingStore) DeletePrefix(context.Context, string) error { return nil }

// T009 against the real ffprobe (installed in CI's integration job).
func TestFFprobeReadsAudioDuration(t *testing.T) {
	processor, err := NewFFmpegProcessor(fileProcessingStore{}, "ffmpeg", "ffprobe", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"silent-3s.mp3": 3, "silent-60s.mp3": 60} {
		got, err := processor.ProbeAudioDuration(context.Background(), ObjectVersion{AssetVersionID: "v", StorageObjectKey: name, StorageObjectVersion: "1"})
		if err != nil || got != want {
			t.Fatalf("%s duration = %d, %v; want %d", name, got, err, want)
		}
	}
	for _, name := range []string{"not-audio.mp3", "one-page.pdf"} {
		if _, err := processor.ProbeAudioDuration(context.Background(), ObjectVersion{AssetVersionID: "v", StorageObjectKey: name, StorageObjectVersion: "1"}); !errors.Is(err, ErrAudioUnreadable) {
			t.Fatalf("%s = %v, want ErrAudioUnreadable", name, err)
		}
	}
}
