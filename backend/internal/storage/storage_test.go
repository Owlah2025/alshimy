package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestClientSeparatesInternalOperationsFromBrowserPresigning(t *testing.T) {
	var (
		mu       sync.Mutex
		requests []string
	)
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "stored bytes")
		}
	}))
	t.Cleanup(internal.Close)

	client, err := New(context.Background(), Options{
		Endpoint:        internal.URL,
		PresignEndpoint: "https://storage.alshimy.example",
		AccessKey:       "access",
		SecretKey:       "secret",
		Bucket:          "private-media",
		Region:          "us-east-1",
		UsePathStyle:    true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	ctx := context.Background()
	if err := client.PutObject(ctx, "lesson/video.mp4", []byte("stored bytes"), "video/mp4"); err != nil {
		t.Fatalf("PutObject: %v", err)
	}
	if _, _, err := client.HeadObject(ctx, "lesson/video.mp4"); err != nil {
		t.Fatalf("HeadObject: %v", err)
	}
	if _, err := client.DownloadObject(ctx, "lesson/video.mp4"); err != nil {
		t.Fatalf("DownloadObject: %v", err)
	}

	wantRequests := []string{
		"PUT /private-media/lesson/video.mp4",
		"HEAD /private-media/lesson/video.mp4",
		"GET /private-media/lesson/video.mp4",
	}
	mu.Lock()
	gotRequests := append([]string(nil), requests...)
	mu.Unlock()
	if !reflect.DeepEqual(gotRequests, wantRequests) {
		t.Fatalf("internal requests = %v, want %v", gotRequests, wantRequests)
	}

	assertPresignedUploadOrigin(t, client, "https", "storage.alshimy.example")
}

func TestPresigningDefaultsToTheInternalEndpoint(t *testing.T) {
	client, err := New(context.Background(), Options{
		Endpoint:     "http://minio.internal:9000",
		AccessKey:    "access",
		SecretKey:    "secret",
		Bucket:       "private-media",
		Region:       "us-east-1",
		UsePathStyle: true,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	assertPresignedUploadOrigin(t, client, "http", "minio.internal:9000")
}

func assertPresignedUploadOrigin(t *testing.T, client *Client, scheme, host string) {
	t.Helper()
	rawURL, err := client.PresignPutURL(context.Background(), "lesson/video.mp4", "video/mp4", time.Minute)
	if err != nil {
		t.Fatalf("presign PUT: %v", err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse presigned PUT URL: %v", err)
	}
	if parsed.Scheme != scheme || parsed.Host != host {
		t.Fatalf("presigned PUT origin = %s://%s, want %s://%s", parsed.Scheme, parsed.Host, scheme, host)
	}
	if parsed.Path != "/private-media/lesson/video.mp4" {
		t.Fatalf("presigned PUT path = %q", parsed.Path)
	}
	if parsed.Query().Get("X-Amz-Signature") == "" {
		t.Fatal("presigned PUT URL has no signature")
	}
}

func TestPublicURL(t *testing.T) {
	for _, tc := range []struct{ base, key, want string }{
		{"https://media.alshimy.example", "media/a/b.mp3", "https://media.alshimy.example/media/a/b.mp3"},
		{"http://localhost:9000/alshimy-public/", "media/a/b.pdf", "http://localhost:9000/alshimy-public/media/a/b.pdf"},
		// Every address that is saved or cached already has to stay the same,
		// so what a key becomes in an address is written out here.
		{"https://media.alshimy.example", "media/a/درس 1.mp3", "https://media.alshimy.example/media/a/%D8%AF%D8%B1%D8%B3%201.mp3"},
		{"https://media.alshimy.example", "media/a/b+c=d&e:f@g$h.mp3", "https://media.alshimy.example/media/a/b+c=d&e:f@g$h.mp3"},
		{"https://media.alshimy.example", "media/a/50%?x#y;z,.mp3", "https://media.alshimy.example/media/a/50%25%3Fx%23y%3Bz%2C.mp3"},
		{"https://media.alshimy.example", "media//a/", "https://media.alshimy.example/media//a/"},
		{"", "media/a/b.pdf", ""},
		{"https://media.alshimy.example", "", ""},
	} {
		if got := PublicURL(tc.base, tc.key); got != tc.want {
			t.Errorf("PublicURL(%q, %q) = %q, want %q", tc.base, tc.key, got, tc.want)
		}
	}
}

func TestPublicCopyRefusesWithoutAPublicBucket(t *testing.T) {
	var client Client
	if err := client.CopyToPublic(context.Background(), "quarantine/x", "etag:\"a\"", "media/a/b.mp3", "audio/mpeg", 10, "a.mp3"); !errors.Is(err, ErrPublicBucketNotConfigured) {
		t.Fatalf("err = %v", err)
	}
	if err := client.DeletePublicObject(context.Background(), "media/a/b.mp3"); !errors.Is(err, ErrPublicBucketNotConfigured) {
		t.Fatalf("err = %v", err)
	}
}
