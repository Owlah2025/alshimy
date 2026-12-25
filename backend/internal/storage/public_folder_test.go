package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const (
	filmOne = "media/f1000000-0000-0000-0000-000000000001/"
	filmTwo = "media/f1000000-0000-0000-0000-000000000002/"
)

// stubbornTransport is a storage with two pages of files that refuses to delete
// some of them and answers 200, which is how S3 says it.
type stubbornTransport struct {
	keeps  string
	broken string
	asked  []string
}

func (s *stubbornTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	query := request.URL.Query()
	prefix, page := query.Get("prefix"), query.Get("continuation-token")
	answer, status := "", http.StatusOK
	switch {
	case request.Method == http.MethodGet && s.broken != "" && strings.HasPrefix(prefix, s.broken):
		status, answer = http.StatusForbidden, `<Error><Code>AccessDenied</Code></Error>`
	case request.Method == http.MethodGet && page == "":
		answer = `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>2</NextContinuationToken>` +
			`<Contents><Key>` + prefix + `a.ts</Key></Contents><Contents><Key>` + prefix + `b.ts</Key></Contents></ListBucketResult>`
	case request.Method == http.MethodGet:
		answer = `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>` + prefix + `c.ts</Key></Contents></ListBucketResult>`
	default:
		body, _ := io.ReadAll(request.Body)
		for _, part := range strings.Split(string(body), "<Key>")[1:] {
			key, _, _ := strings.Cut(part, "</Key>")
			s.asked = append(s.asked, strings.TrimPrefix(request.URL.Path, "/")+key)
			if s.keeps != "" && strings.HasSuffix(key, s.keeps) {
				answer += `<Error><Key>` + key + `</Key><Code>InternalError</Code></Error>`
			}
		}
		answer = `<DeleteResult>` + answer + `</DeleteResult>`
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{"Content-Type": []string{"application/xml"}},
		Body: io.NopCloser(strings.NewReader(answer)), ContentLength: int64(len(answer)), Request: request,
	}, nil
}

func stubbornClient(transport http.RoundTripper) *Client {
	return &Client{
		s3: s3.NewFromConfig(aws.Config{
			Region: "us-east-1", Credentials: credentials.NewStaticCredentialsProvider("access", "secret", ""),
			HTTPClient: &http.Client{Transport: transport}, RetryMaxAttempts: 1,
		}, func(options *s3.Options) {
			options.BaseEndpoint = aws.String("http://storage.test")
			options.UsePathStyle = true
		}),
		bucket: "private", publicBucket: "public",
	}
}

func joined(bucket, prefix string, names ...string) []string {
	keys := make([]string, len(names))
	for i, name := range names {
		keys[i] = bucket + prefix + name
	}
	return keys
}

// A file that the storage keeps is named, and the others are deleted all the
// same: a half deleted folder must not count as deleted (spec 005, FR-034).
func TestDeletePrefixNamesTheFilesThatWereKept(t *testing.T) {
	storage := &stubbornTransport{keeps: "b.ts"}
	err := stubbornClient(storage).DeletePrefix(context.Background(), "processing/x/")
	var kept *NotDeletedError
	if !errors.As(err, &kept) || !reflect.DeepEqual(kept.Keys, []string{"processing/x/b.ts"}) {
		t.Fatalf("error = %v, want the one file that was kept", err)
	}
	if want := joined("private", "processing/x/", "a.ts", "b.ts", "c.ts"); !reflect.DeepEqual(storage.asked, want) {
		t.Fatalf("deleted %v, want %v", storage.asked, want)
	}
	if err := stubbornClient(&stubbornTransport{}).DeletePrefix(context.Background(), "processing/x/"); err != nil {
		t.Fatalf("a folder that went whole: %v", err)
	}
}

// Each folder stands for itself: one that is not gone whole is left out of the
// answer and does not hold up the others.
func TestDeletePublicFoldersSaysWhichAreGone(t *testing.T) {
	storage := &stubbornTransport{broken: filmOne}
	gone, err := stubbornClient(storage).DeletePublicFolders(context.Background(), filmOne, filmTwo)
	if err == nil || !reflect.DeepEqual(gone, []string{filmTwo}) {
		t.Fatalf("gone = %v, %v, want only the second and an error", gone, err)
	}
	if want := joined("public", filmTwo, "a.ts", "b.ts", "c.ts"); !reflect.DeepEqual(storage.asked, want) {
		t.Fatalf("deleted %v, want %v", storage.asked, want)
	}
	gone, err = stubbornClient(&stubbornTransport{keeps: "c.ts"}).DeletePublicFolders(context.Background(), filmOne)
	var kept *NotDeletedError
	if !errors.As(err, &kept) || len(gone) != 0 {
		t.Fatalf("gone = %v, %v, want nothing and the file that was kept", gone, err)
	}
}

// A short or strange name would delete the sound of every lesson.
func TestOnlyTheFolderOfAFilmIsDeleted(t *testing.T) {
	try := filmOne + "hls/0123456789abcdef01234567/"
	for _, folder := range []string{
		"", "/", "media", "media/", "media/f1000000", strings.TrimSuffix(filmOne, "/"), filmOne + "hls", filmOne + "hls/", filmOne + "hls/0123/",
		filmOne + "../", "quarantine/f1000000-0000-0000-0000-000000000001/", "/" + filmOne, strings.TrimSuffix(try, "/"), try + "480p/", filmOne + "\n",
	} {
		storage := &stubbornTransport{}
		gone, err := stubbornClient(storage).DeletePublicFolders(context.Background(), folder)
		if err == nil || len(gone) != 0 || len(storage.asked) != 0 {
			t.Errorf("%q: gone %v, asked for %v, error %v", folder, gone, storage.asked, err)
		}
	}
	for _, folder := range []string{filmOne, try} {
		if gone, err := stubbornClient(&stubbornTransport{}).DeletePublicFolders(context.Background(), folder); err != nil || len(gone) != 1 {
			t.Errorf("%q: gone %v, %v", folder, gone, err)
		}
	}
	client := stubbornClient(&stubbornTransport{})
	client.publicBucket = ""
	if _, err := client.DeletePublicFolders(context.Background(), filmOne); !errors.Is(err, ErrPublicBucketNotConfigured) {
		t.Errorf("without a public bucket: %v", err)
	}
}

// headerTransport keeps the headers of what is written, and says afterwards that
// it has all of it but lost bytes.
type headerTransport struct {
	path   string
	header http.Header
	body   string
	lost   int
}

func (h *headerTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	answer := &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{}, Body: http.NoBody, Request: request}
	if request.Method == http.MethodHead {
		answer.ContentLength = int64(len("bytes") - h.lost)
		answer.Header.Set("Content-Length", strconv.FormatInt(answer.ContentLength, 10))
		return answer, nil
	}
	body, _ := io.ReadAll(request.Body)
	h.path, h.header, h.body = request.URL.Path, request.Header, string(body)
	return answer, nil
}

func TestPutPublicFileKnowsTheFilesOfAFilm(t *testing.T) {
	local := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(local, []byte("bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	try := filmOne + "hls/0123456789abcdef01234567/"
	for name, want := range map[string]struct{ contentType, disposition string }{
		"master.m3u8":        {"application/vnd.apple.mpegurl", ""},
		"480p/playlist.m3u8": {"application/vnd.apple.mpegurl", ""},
		"720p/segment000.ts": {"video/mp2t", ""},
		"sound.mp3":          {"audio/mpeg", audioDisposition("درس تجريبي")},
	} {
		sent := &headerTransport{}
		if err := stubbornClient(sent).PutPublicFile(context.Background(), try+name, local, "درس تجريبي"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if sent.path != "/public/"+try+name || !strings.Contains(sent.body, "bytes") {
			t.Errorf("%s was written to %s as %q", name, sent.path, sent.body)
		}
		got := fmt.Sprintf("%s | %s | %s", sent.header.Get("Content-Type"), sent.header.Get("Content-Disposition"), sent.header.Get("Cache-Control"))
		if want := want.contentType + " | " + want.disposition + " | public, max-age=2592000, s-maxage=31536000, immutable"; got != want {
			t.Errorf("%s: headers = %s\nwant %s", name, got, want)
		}
	}
	for _, key := range []string{
		"", filmOne + "sound.mp3", try + "film.mp4", try + "index.html", try + "../sound.mp3", try + "480p/", "quarantine/x/master.m3u8",
		try + "480p/a b.ts", try + url.PathEscape("درس") + ".ts",
	} {
		sent := &headerTransport{}
		if err := stubbornClient(sent).PutPublicFile(context.Background(), key, local, ""); err == nil || sent.path != "" {
			t.Errorf("%q was written: %v", key, err)
		}
	}
	if err := stubbornClient(&headerTransport{lost: 1}).PutPublicFile(context.Background(), try+"480p/s00000.ts", local, ""); err == nil {
		t.Error("a file that arrived without its last byte counts as stored")
	}
	client := stubbornClient(&headerTransport{})
	if err := client.PutPublicFile(context.Background(), try+"master.m3u8", local+"-missing", ""); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
	client.publicBucket = ""
	if err := client.PutPublicFile(context.Background(), try+"master.m3u8", local, ""); !errors.Is(err, ErrPublicBucketNotConfigured) {
		t.Errorf("without a public bucket: %v", err)
	}
}
