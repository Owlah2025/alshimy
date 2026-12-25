package media

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/Owlah2025/alshimy/backend/internal/queue"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// scratchPrefix begins the name of every folder in which a film is prepared.
const scratchPrefix = "alshimy-film-"

// RemoveLeftovers empties the scratch folder of what a worker that was killed
// left there: folders of films, and originals of sound files. Nothing else in it
// is touched. It is called before the worker begins to work, and by no program
// that may run beside a worker.
func RemoveLeftovers() error { return removeLeftovers(os.TempDir()) }

func removeLeftovers(directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return fmt.Errorf("reading the scratch folder: %w", err)
	}
	var failures []error
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), scratchPrefix) || strings.HasPrefix(entry.Name(), storage.DownloadPrefix) {
			failures = append(failures, os.RemoveAll(filepath.Join(directory, entry.Name())))
		}
	}
	return errors.Join(failures...)
}

// RoomFor answers whether the disk has room for a film: for its original and for
// keepFree, which holds what is made of it and what the rest of the server
// needs. Without room the answer is queue.ErrNotYet: the film waits and loses no
// try.
func RoomFor(keepFree int64) func(sizeBytes int64) error { return roomFor(keepFree, freeDisk) }

func roomFor(keepFree int64, free func() (int64, error)) func(int64) error {
	return func(sizeBytes int64) error {
		have, err := free()
		if err != nil {
			return fmt.Errorf("asking how much of the disk is free: %w", err)
		}
		if have < sizeBytes+keepFree {
			return queue.ErrNotYet
		}
		return nil
	}
}

func freeDisk() (int64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(os.TempDir(), &disk); err != nil {
		return 0, err
	}
	return int64(disk.Bavail) * int64(disk.Bsize), nil
}
