package media

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Owlah2025/alshimy/backend/internal/queue"
)

func TestAFilmBeginsOnlyWithRoomForItselfAndTheRest(t *testing.T) {
	const gigabyte = int64(1) << 30
	broken := errors.New("no disk")
	for name, tc := range map[string]struct {
		free, film int64
		err, want  error
	}{
		"room to the byte":      {free: 28 * gigabyte, film: 4 * gigabyte},
		"one byte too few":      {free: 28*gigabyte - 1, film: 4 * gigabyte, want: queue.ErrNotYet},
		"a small film has room": {free: 28*gigabyte - 1, film: gigabyte},
		"only the film fits":    {free: 5 * gigabyte, film: 4 * gigabyte, want: queue.ErrNotYet},
		"nobody knows":          {err: broken, film: 1, want: broken},
	} {
		room := roomFor(24*gigabyte, func() (int64, error) { return tc.free, tc.err })
		if err := room(tc.film); !errors.Is(err, tc.want) || (err == nil) != (tc.want == nil) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if free, err := freeDisk(); err != nil || free <= 0 {
		t.Errorf("the real disk has %d bytes, %v", free, err)
	}
	if err := RoomFor(1 << 62)(1); !errors.Is(err, queue.ErrNotYet) {
		t.Errorf("the real disk has room for everything: %v", err)
	}
}

func TestOnlyTheWorkersOwnLeftoversGo(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"alshimy-film-1/720p/s00000.ts", "alshimy-film-2/original", "alshimy-download-3", "somebody/else", "alshimy-notes", "film-4"} {
		path := filepath.Join(directory, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := removeLeftovers(directory); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	if want := []string{"alshimy-notes", "film-4", "somebody"}; !slices.Equal(left, want) {
		t.Errorf("left are %v, want %v", left, want)
	}
	if err := removeLeftovers(filepath.Join(directory, "missing")); err == nil {
		t.Error("a scratch folder that is not there is no error")
	}
}
