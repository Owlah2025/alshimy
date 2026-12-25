//go:build integration

package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

// T007, FR-014: a validated private object is copied server-side to the public
// bucket and served from its public address without a signature, while the
// private original stays unreadable without one.
func TestCopyToPublic_RealMinIO(t *testing.T) {
	ctx := context.Background()
	options := testOptions()
	options.PublicBucket = "alshimy-public"
	options.PublicBaseURL = "http://localhost:9000/alshimy-public"
	c, err := New(ctx, options)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := c.CheckPublicBucket(ctx); err != nil {
		t.Fatalf("CheckPublicBucket: %v", err)
	}

	// The space holds the way a key is written in the address of the original.
	sourceKey := "quarantine/" + uuid.NewString() + "/lesson 1.mp3"
	body := bytes.Repeat([]byte{0xFF, 0xFB, 0x90, 0x00}, 256)
	if err := c.PutObject(ctx, sourceKey, body, "audio/mpeg"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	identity, err := c.MultipartObjectIdentity(ctx, sourceKey)
	if err != nil || identity == "" {
		t.Fatalf("source identity = %q, %v", identity, err)
	}

	publicKey := "media/" + uuid.NewString() + "/" + uuid.NewString() + ".mp3"
	if err := c.CopyToPublic(ctx, sourceKey, identity, publicKey, "audio/mpeg", int64(len(body)), "الدرس الأول.mp3"); err != nil {
		t.Fatalf("CopyToPublic: %v", err)
	}

	resp, err := httpClient.Get(c.PublicURL(publicKey))
	if err != nil {
		t.Fatalf("GET public copy: %v", err)
	}
	got, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
		t.Fatalf("public GET = %d with %d bytes", resp.StatusCode, len(got))
	}
	if resp.Header.Get("Content-Type") != "audio/mpeg" {
		t.Errorf("Content-Type = %q", resp.Header.Get("Content-Type"))
	}
	// Spec 009, FR-033: 30 days in a browser, a year at Cloudflare.
	if got := resp.Header.Get("Cache-Control"); got != "public, max-age=2592000, s-maxage=31536000, immutable" {
		t.Errorf("Cache-Control = %q", got)
	}
	// Spec 003, FR-023: a visitor saves the file under the name it came with.
	if got := resp.Header.Get("Content-Disposition"); got != audioDisposition("الدرس الأول.mp3") {
		t.Errorf("Content-Disposition = %q", got)
	}
	pdfKey := "media/" + uuid.NewString() + "/" + uuid.NewString() + ".pdf"
	if err := c.CopyToPublic(ctx, sourceKey, identity, pdfKey, "application/pdf", int64(len(body)), "matn.pdf"); err != nil {
		t.Fatalf("CopyToPublic of a PDF: %v", err)
	}
	pdf, err := httpClient.Get(c.PublicURL(pdfKey))
	if err != nil {
		t.Fatal(err)
	}
	pdf.Body.Close()
	if got := pdf.Header.Get("Content-Disposition"); pdf.StatusCode != http.StatusOK || got != "" {
		t.Errorf("a PDF opens in the browser: status %d, Content-Disposition %q", pdf.StatusCode, got)
	}

	private, err := httpClient.Get(PublicURL("http://localhost:9000/alshimy-video", sourceKey))
	if err != nil {
		t.Fatalf("GET private original: %v", err)
	}
	private.Body.Close()
	if private.StatusCode == http.StatusOK {
		t.Fatal("the private original was readable without a signature")
	}

	// A replaced or missing original is never published silently: a strong ETag
	// that does not match any more is refused, and so is a key without a file.
	refused := "media/" + uuid.NewString() + "/x.mp3"
	if err := c.CopyToPublic(ctx, sourceKey, `etag:"0000000000000000000000000000dead"`, refused, "audio/mpeg", int64(len(body)), ""); !errors.Is(err, ErrCopySourceGone) {
		t.Fatalf("publishing with a stale ETag = %v, want ErrCopySourceGone", err)
	}
	if err := c.CopyToPublic(ctx, "quarantine/"+uuid.NewString()+"/missing.mp3", "", refused, "audio/mpeg", int64(len(body)), ""); !errors.Is(err, ErrCopySourceGone) {
		t.Fatalf("publishing a missing original = %v, want ErrCopySourceGone", err)
	}
	nothing, err := httpClient.Get(c.PublicURL(refused))
	if err != nil {
		t.Fatal(err)
	}
	nothing.Body.Close()
	if nothing.StatusCode == http.StatusOK {
		t.Fatal("a refused copy is served")
	}

	// A wrong size is caught after the copy.
	if err := c.CopyToPublic(ctx, sourceKey, identity, "media/"+uuid.NewString()+"/x.mp3", "audio/mpeg", int64(len(body))+1, ""); err == nil {
		t.Fatal("a size mismatch was accepted")
	}
	if err := c.DeletePublicObject(ctx, publicKey); err != nil {
		t.Fatalf("DeletePublicObject: %v", err)
	}
	gone, err := httpClient.Get(c.PublicURL(publicKey))
	if err != nil {
		t.Fatal(err)
	}
	gone.Body.Close()
	if gone.StatusCode == http.StatusOK {
		t.Fatal("a deleted public object is still served")
	}
}
