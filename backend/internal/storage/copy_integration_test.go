//go:build integration

package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
)

// D-119 item 10: a full Lesson copy duplicates the exact source object version
// server-side, in one request or part by part above the single-copy ceiling,
// and the destination gets its own immutable identity.
func TestCopyObjectVersionCopiesExactBytes_RealMinIO(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx, testOptions())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	body := make([]byte, 11*1024*1024+17)
	if _, err := rand.Read(body); err != nil {
		t.Fatal(err)
	}
	sourceKey := "integration-copy/source with space/object"
	if err := c.PutObject(ctx, sourceKey, body, "application/pdf"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	sourceVersion, err := c.MultipartObjectIdentity(ctx, sourceKey)
	if err != nil || sourceVersion == "" {
		t.Fatalf("source identity = %q, %v", sourceVersion, err)
	}
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])

	defaultMax, defaultPart := SingleCopyMaxBytes, copyPartBytes
	t.Cleanup(func() { SingleCopyMaxBytes, copyPartBytes = defaultMax, defaultPart })
	for name, configure := range map[string]func(){
		"single request": func() { SingleCopyMaxBytes, copyPartBytes = defaultMax, defaultPart },
		"part by part":   func() { SingleCopyMaxBytes, copyPartBytes = 1024, 5*1024*1024 },
	} {
		t.Run(name, func(t *testing.T) {
			configure()
			destination := "integration-copy/" + name + "/copy"
			identity, err := c.CopyObjectVersion(ctx, sourceKey, sourceVersion, destination, "application/pdf", int64(len(body)))
			if err != nil {
				t.Fatalf("CopyObjectVersion: %v", err)
			}
			size, exists, err := c.HeadObjectVersion(ctx, destination, identity)
			if err != nil || !exists || size != int64(len(body)) {
				t.Fatalf("copied head = %d, %v, %v", size, exists, err)
			}
			got, err := c.HashObjectVersion(ctx, destination, identity)
			if err != nil || got != want {
				t.Fatalf("copied hash = %s, %v; want %s", got, err, want)
			}
			copied, err := c.DownloadObject(ctx, destination)
			if err != nil || !bytes.Equal(copied, body) {
				t.Fatalf("copied bytes differ (err=%v)", err)
			}
		})
	}

	if _, err := c.CopyObjectVersion(ctx, sourceKey, sourceKey, sourceKey, "application/pdf", 1); err == nil {
		t.Fatal("copying an object onto itself succeeded")
	}
	// A stale strong ETag is never silently replaced by the current object.
	if _, err := c.CopyObjectVersion(ctx, sourceKey, `etag:"0000000000000000000000000000dead"`, "integration-copy/stale", "application/pdf", int64(len(body))); !errors.Is(err, ErrCopySourceGone) {
		t.Fatalf("copying with a stale ETag = %v, want ErrCopySourceGone", err)
	}
	if _, err := c.CopyObjectVersion(ctx, "integration-copy/missing", "", "integration-copy/none", "application/pdf", 10); !errors.Is(err, ErrCopySourceGone) {
		t.Fatalf("copying a missing object = %v, want ErrCopySourceGone", err)
	}
}
