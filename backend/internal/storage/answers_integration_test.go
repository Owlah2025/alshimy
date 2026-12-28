//go:build integration

package storage

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// FR-021, FR-034: a published answer is heard at an address of its own, the
// private file stays closed, and after the copy was deleted nothing is there.
func TestPublishedAnswer_RealMinIO(t *testing.T) {
	ctx := context.Background()
	options := testOptions()
	options.PublicBucket = "alshimy-public"
	options.PublicBaseURL = "http://localhost:9000/alshimy-public"
	c, err := New(ctx, options)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	name := uuid.New()
	private := "voice/" + uuid.NewString() + "/0123456789abcdef01234567/answer.mp3"
	public := "answers/" + hex.EncodeToString(name[:]) + "/answer.mp3"
	body := bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x00}, 256)
	if err := c.PutObject(ctx, private, body, "audio/mpeg"); err != nil {
		t.Fatal(err)
	}
	get := func(address string) (*http.Response, []byte) {
		t.Helper()
		response, err := httpClient.Get(address)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = response.Body.Close() }()
		heard, _ := io.ReadAll(response.Body)
		return response, heard
	}

	if response, _ := get(c.PublicURL(public)); response.StatusCode == http.StatusOK {
		t.Fatal("the answer is public before it was published")
	}
	if err := c.CopyAnswerToPublic(ctx, private, public); err != nil {
		t.Fatalf("copying: %v", err)
	}
	response, heard := get(c.PublicURL(public))
	if response.StatusCode != http.StatusOK || !bytes.Equal(heard, body) ||
		response.Header.Get("Content-Type") != "audio/mpeg" || response.Header.Get("Cache-Control") != answerCacheControl || response.Header.Get("Content-Disposition") != "" {
		t.Fatalf("the copy = %d with %d bytes, %v", response.StatusCode, len(heard), response.Header)
	}
	for _, address := range []string{"http://localhost:9000/" + options.Bucket + "/" + private, c.PublicURL(private)} {
		if response, _ := get(address); response.StatusCode == http.StatusOK {
			t.Errorf("%s can be read by anybody", address)
		}
	}
	for range 2 {
		if err := c.DeletePublicObject(ctx, public); err != nil {
			t.Fatalf("deleting: %v", err)
		}
	}
	if response, _ := get(c.PublicURL(public)); response.StatusCode != http.StatusNotFound {
		t.Errorf("a deleted answer answers %d", response.StatusCode)
	}
	if err := c.CopyAnswerToPublic(ctx, "voice/"+uuid.NewString()+"/0123456789abcdef01234567/answer.mp3", public); !errors.Is(err, ErrCopySourceGone) {
		t.Errorf("a recording that is gone: %v", err)
	}
}
