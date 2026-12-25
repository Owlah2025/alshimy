//go:build integration

package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

func testOptions() Options {
	return Options{
		Endpoint:     "http://localhost:9000",
		AccessKey:    "alshimyminio",
		SecretKey:    "alshimyminio",
		Bucket:       "alshimy-video",
		Region:       "us-east-1",
		UsePathStyle: true,
	}
}

func TestPresignPutAndRead_RealMinIO(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx, testOptions())
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	key := "integration-test/hello.txt"
	body := []byte("hello from alshimy video pipeline integration test")

	putURL, err := c.PresignPutURL(ctx, key, "text/plain", 5*time.Minute)
	if err != nil {
		t.Fatalf("PresignPutURL: %v", err)
	}

	req, err := http.NewRequest(http.MethodPut, putURL, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("building PUT request: %v", err)
	}
	req.Header.Set("Content-Type", "text/plain")
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("PUT to presigned URL failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		t.Fatalf("PUT returned %d: %s", resp.StatusCode, respBody)
	}

	size, exists, err := c.HeadObject(ctx, key)
	if err != nil {
		t.Fatalf("HeadObject: %v", err)
	}
	if !exists {
		t.Fatalf("object %q does not exist after PUT", key)
	}
	if size != int64(len(body)) {
		t.Fatalf("expected size %d, got %d", len(body), size)
	}

	got, err := c.DownloadObject(ctx, key)
	if err != nil {
		t.Fatalf("DownloadObject: %v", err)
	}
	if string(got) != string(body) {
		t.Fatalf("round-tripped content mismatch: got %q, want %q", got, body)
	}
}

func TestOpenObject_RealMinIO(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx, testOptions())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	const key = "integration-test/whole.bin"
	body := bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x00}, 300_000)
	if err := c.PutObject(ctx, key, body, "audio/mpeg"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	file, size, err := c.OpenObject(ctx, key)
	if err != nil {
		t.Fatalf("OpenObject: %v", err)
	}
	defer file.Close()
	got, err := io.ReadAll(file)
	if err != nil || !bytes.Equal(got, body) || size != int64(len(body)) {
		t.Errorf("read %d bytes of %d, want %d: %v", len(got), size, len(body), err)
	}
	if file, _, err := c.OpenObject(ctx, "integration-test/not-there.bin"); file != nil || !errors.Is(err, ErrObjectGone) {
		t.Errorf("an object that is not there: %v", err)
	}
}

func TestProtectedMediaObjectsRejectUnsignedMinIOReads(t *testing.T) {
	ctx := context.Background()
	c, err := New(ctx, testOptions())
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	keys := []string{
		"integration-protected/hls/master.m3u8",
		"integration-protected/hls/720p/segment-0001.ts",
		"integration-protected/resources/guide.pdf",
		"integration-protected/labs/starter.zip",
		"integration-protected/previews/preview.m3u8",
	}
	for _, key := range keys {
		if err := c.PutObject(ctx, key, []byte("private "+key), "application/octet-stream"); err != nil {
			t.Fatalf("PutObject(%q): %v", key, err)
		}
		unsigned, err := http.NewRequest(http.MethodGet, "http://localhost:9000/alshimy-video/"+key, nil)
		if err != nil {
			t.Fatalf("building unsigned GET for %q: %v", key, err)
		}
		response, err := httpClient.Do(unsigned)
		if err != nil {
			t.Fatalf("unsigned GET for %q: %v", key, err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode < http.StatusBadRequest || response.StatusCode == http.StatusOK {
			t.Fatalf("unsigned GET for private %q returned %d, want refusal", key, response.StatusCode)
		}
		// The refusal is about the missing key, not about a missing file.
		if stored, err := c.DownloadObject(ctx, key); err != nil || string(stored) != "private "+key {
			t.Fatalf("reading %q with the site's own key = %q, %v", key, stored, err)
		}
	}
}
