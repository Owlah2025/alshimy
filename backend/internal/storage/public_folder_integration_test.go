//go:build integration

package storage

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// TestPublicFolder_RealMinIO writes the folder of a film, reads it as a visitor
// does, and deletes it: more files than one answer of the storage lists, and
// nothing of the film beside it.
func TestPublicFolder_RealMinIO(t *testing.T) {
	ctx := context.Background()
	options := testOptions()
	options.PublicBucket = "alshimy-public"
	options.PublicBaseURL = "http://localhost:9000/alshimy-public"
	c, err := New(ctx, options)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	local := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(local, []byte("bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(key string) (*http.Response, string) {
		t.Helper()
		response, err := httpClient.Get(c.PublicURL(key))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		body, _ := io.ReadAll(response.Body)
		return response, string(body)
	}

	film, other := "media/"+uuid.NewString()+"/", "media/"+uuid.NewString()+"/"
	const try = "hls/0123456789abcdef01234567/"
	beside := other + try + "master.m3u8"
	for key, contentType := range map[string]string{
		film + try + "master.m3u8":        "application/vnd.apple.mpegurl",
		film + try + "480p/playlist.m3u8": "application/vnd.apple.mpegurl",
		film + try + "480p/segment000.ts": "video/mp2t",
		film + try + "sound.mp3":          "audio/mpeg",
		beside:                            "application/vnd.apple.mpegurl",
	} {
		if err := c.PutPublicFile(ctx, key, local, "درس تجريبي"); err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		response, body := get(key)
		if response.StatusCode != http.StatusOK || body != "bytes" || response.Header.Get("Content-Type") != contentType ||
			response.Header.Get("Cache-Control") != publicCacheControl {
			t.Errorf("%s = %d %q, %v", key, response.StatusCode, body, response.Header)
		}
	}
	if response, _ := get(film + try + "sound.mp3"); response.Header.Get("Content-Disposition") != audioDisposition("درس تجريبي") {
		t.Errorf("the sound is saved as %q", response.Header.Get("Content-Disposition"))
	}

	// One answer of the storage names at most 1,000 files.
	var work sync.WaitGroup
	failures, places := make(chan error, 1100), make(chan struct{}, 16)
	for n := 1; n <= 1050; n++ {
		work.Add(1)
		go func() {
			defer work.Done()
			places <- struct{}{}
			defer func() { <-places }()
			if err := c.PutPublicFile(ctx, fmt.Sprintf("%s%s480p/segment%03d.ts", film, try, n), local, ""); err != nil {
				failures <- err
			}
		}()
	}
	work.Wait()
	close(failures)
	for err := range failures {
		t.Fatalf("writing the pieces: %v", err)
	}

	for _, when := range []string{"the folder", "a folder that is gone already"} {
		if gone, err := c.DeletePublicFolders(ctx, film); err != nil || len(gone) != 1 {
			t.Fatalf("deleting %s: %v, %v", when, gone, err)
		}
	}
	for _, name := range []string{"master.m3u8", "sound.mp3", "480p/segment000.ts", "480p/segment999.ts", "480p/segment1050.ts"} {
		if response, _ := get(film + try + name); response.StatusCode == http.StatusOK {
			t.Errorf("%s is still served", name)
		}
	}
	if response, _ := get(beside); response.StatusCode != http.StatusOK {
		t.Error("the film beside it went too")
	}
	if _, err := c.DeletePublicFolders(ctx, other); err != nil {
		t.Fatal(err)
	}
}
