package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// ErrPublicBucketNotConfigured means the client was built without a public
// bucket, so it cannot publish media.
var ErrPublicBucketNotConfigured = errors.New("public media bucket is not configured")

// SingleCopyMaxBytes is the largest object one S3 CopyObject request copies.
var SingleCopyMaxBytes int64 = 5 * 1024 * 1024 * 1024

// ErrCopySourceGone reports that the exact source object version no longer
// exists or no longer matches its recorded identity. Retrying cannot help.
var ErrCopySourceGone = errors.New("copy source object version is gone")

// objectGone tells an answer of the storage about the exact object that was
// asked for from a failure of the storage.
func objectGone(err error) bool {
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.ErrorCode() {
	case "NoSuchKey", "NoSuchVersion", "NotFound", "PreconditionFailed":
		return true
	}
	return false
}

func copySourceError(sourceKey, destinationKey string, err error) error {
	if objectGone(err) {
		return fmt.Errorf("%w: copying %q to %q: %v", ErrCopySourceGone, sourceKey, destinationKey, err)
	}
	return fmt.Errorf("copying object %q to %q: %w", sourceKey, destinationKey, err)
}

// publicCacheControl lets a browser keep a published file for 30 days and
// Cloudflare for a year. Every public key is random and written once, so its
// bytes never change (PRD §7); a replacement is a new key. Cloudflare's copies
// are cleared when the file is deleted (internal/edgecache). Nobody can clear a
// browser's, so those get the shorter time (spec 009, FR-033).
const publicCacheControl = "public, max-age=2592000, s-maxage=31536000, immutable"

// CopyToPublic copies the exact stored private object version at sourceKey to
// publicKey in the public bucket, server-side, and checks the copy's size.
// The source identity is honoured exactly as for reads: a version id selects
// that version and a strong ETag must still match, so a replaced source is
// never published silently (spec 002, T007).
//
// filename is the name the admin's file came with. An MP3 is saved under it when
// a visitor downloads the public copy (spec 003, FR-023).
func (c *Client) CopyToPublic(ctx context.Context, sourceKey, sourceVersion, publicKey, contentType string, sizeBytes int64, filename string) error {
	if c.publicBucket == "" {
		return ErrPublicBucketNotConfigured
	}
	if sourceKey == "" || publicKey == "" || !strings.HasPrefix(publicKey, "media/") {
		return errors.New("public copy needs a source key and a media/ destination key")
	}
	if sizeBytes <= 0 || sizeBytes > SingleCopyMaxBytes {
		return fmt.Errorf("public copy size %d is outside 1..%d bytes", sizeBytes, SingleCopyMaxBytes)
	}
	identity, err := parseObjectIdentity(sourceVersion)
	if err != nil {
		return fmt.Errorf("parsing object identity for %q: %w", sourceKey, err)
	}
	source := url.PathEscape(c.bucket) + "/" + escapeKey(sourceKey)
	var ifMatch *string
	switch identity.kind {
	case objectIdentityVersion:
		source += "?versionId=" + url.QueryEscape(identity.value)
	case objectIdentityETag:
		ifMatch = aws.String(identity.value)
	}
	var disposition *string
	if contentType == "audio/mpeg" {
		disposition = aws.String(audioDisposition(filename))
	}
	if _, err := c.s3.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket: aws.String(c.publicBucket), Key: aws.String(publicKey),
		CopySource: aws.String(source), CopySourceIfMatch: ifMatch,
		ContentType: aws.String(contentType), CacheControl: aws.String(publicCacheControl),
		ContentDisposition: disposition,
		MetadataDirective:  types.MetadataDirectiveReplace,
	}); err != nil {
		return copySourceError(sourceKey, publicKey, err)
	}
	return c.checkPublicSize(ctx, publicKey, sizeBytes)
}

// checkPublicSize says whether a copy arrived whole.
func (c *Client) checkPublicSize(ctx context.Context, publicKey string, want int64) error {
	out, err := c.s3.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(c.publicBucket), Key: aws.String(publicKey)})
	if err != nil {
		return fmt.Errorf("checking the public copy %q: %w", publicKey, err)
	}
	if aws.ToInt64(out.ContentLength) != want {
		return fmt.Errorf("public copy %q has %d bytes, want %d", publicKey, aws.ToInt64(out.ContentLength), want)
	}
	return nil
}

// audioDisposition is the header that makes a browser save a public MP3. The
// file is on another domain than the page, where the page's own download link
// would only open it; the audio player ignores the header (research R10).
func audioDisposition(filename string) string {
	const extension, maxRunes = ".mp3", 150
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError || strings.ContainsRune(`/\"'`, r) {
			return -1
		}
		return r
	}, filename)
	if stem := len(name) - len(extension); stem >= 0 && strings.EqualFold(name[stem:], extension) {
		name = name[:stem]
	}
	if runes := []rune(name); len(runes) > maxRunes {
		name = string(runes[:maxRunes])
	}
	if name = strings.Trim(name, " ."); name == "" {
		name = "lesson"
	}
	// QueryEscape, because PathEscape leaves signs that end the name ("=", ":").
	return `attachment; filename="lesson.mp3"; filename*=UTF-8''` + strings.ReplaceAll(url.QueryEscape(name+extension), "+", "%20")
}

// DeletePublicObject removes one published object, for the purge of content
// deleted more than 30 days ago and for an answer that was taken back. A missing
// object is not an error.
func (c *Client) DeletePublicObject(ctx context.Context, publicKey string) error {
	if c.publicBucket == "" {
		return ErrPublicBucketNotConfigured
	}
	if !strings.HasPrefix(publicKey, "media/") && !publicAnswer.MatchString(publicKey) {
		return fmt.Errorf("refusing to delete %q, which is neither under media/ nor a published answer", publicKey)
	}
	if _, err := c.s3.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.publicBucket), Key: aws.String(publicKey),
	}); err != nil {
		return fmt.Errorf("deleting public object %q: %w", publicKey, err)
	}
	return nil
}

// A film is a folder of the public bucket. Every try to prepare it writes a
// folder of its own below, so nothing is ever written over (spec 005).
const filmFolder = `media/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/`

var (
	filmFile        = regexp.MustCompile(`\A` + filmFolder + `hls/[0-9a-f]{24}/(?:[a-z0-9]+/)?[a-z0-9]+(\.m3u8|\.ts|\.mp3)\z`)
	filmOrTryFolder = regexp.MustCompile(`\A` + filmFolder + `(?:hls/[0-9a-f]{24}/)?\z`)
	filmFileTypes   = map[string]string{".m3u8": "application/vnd.apple.mpegurl", ".ts": "video/mp2t", ".mp3": "audio/mpeg"}
)

// PutPublicFile writes one prepared file of a film from the disk and checks that
// it arrived whole. title is the
// name that the sound is saved under when a visitor downloads it.
func (c *Client) PutPublicFile(ctx context.Context, publicKey, localPath, title string) error {
	if c.publicBucket == "" {
		return ErrPublicBucketNotConfigured
	}
	name := filmFile.FindStringSubmatch(publicKey)
	if name == nil {
		return fmt.Errorf("refusing to write %q, which is no file of a film", publicKey)
	}
	file, err := os.Open(localPath)
	if err != nil {
		return fmt.Errorf("opening a prepared file: %w", err)
	}
	defer func() { _ = file.Close() }()
	contentType := filmFileTypes[name[1]]
	var disposition *string
	if contentType == "audio/mpeg" {
		disposition = aws.String(audioDisposition(title))
	}
	if _, err := c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.publicBucket), Key: aws.String(publicKey), Body: file,
		ContentType: aws.String(contentType), CacheControl: aws.String(publicCacheControl), ContentDisposition: disposition,
	}); err != nil {
		return fmt.Errorf("writing public file %q: %w", publicKey, err)
	}
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("reading the size of a prepared file: %w", err)
	}
	out, err := c.s3.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(c.publicBucket), Key: aws.String(publicKey)})
	if err != nil {
		return fmt.Errorf("checking public file %q: %w", publicKey, err)
	}
	if aws.ToInt64(out.ContentLength) != info.Size() {
		return fmt.Errorf("public file %q has %d bytes, want %d", publicKey, aws.ToInt64(out.ContentLength), info.Size())
	}
	return nil
}

// DeletePublicFolders deletes folders of films with everything in them and
// returns those that are gone whole. One that is not does not hold up the
// others. A folder that is gone already counts as gone.
func (c *Client) DeletePublicFolders(ctx context.Context, folders ...string) ([]string, error) {
	if c.publicBucket == "" {
		return nil, ErrPublicBucketNotConfigured
	}
	var gone []string
	var failures []error
	for _, folder := range folders {
		if !filmOrTryFolder.MatchString(folder) {
			failures = append(failures, fmt.Errorf("refusing to delete %q, which is no folder of a film", folder))
			continue
		}
		if err := c.deletePrefix(ctx, c.publicBucket, folder); err != nil {
			failures = append(failures, err)
			continue
		}
		gone = append(gone, folder)
	}
	return gone, errors.Join(failures...)
}

// CheckPublicBucket verifies the public bucket is reachable.
func (c *Client) CheckPublicBucket(ctx context.Context) error {
	if c.publicBucket == "" {
		return ErrPublicBucketNotConfigured
	}
	if _, err := c.s3.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(c.publicBucket)}); err != nil {
		return fmt.Errorf("checking public storage bucket: %w", err)
	}
	return nil
}

// PublicURL returns the address a published key is served from.
func (c *Client) PublicURL(key string) string {
	return PublicURL(c.publicBaseURL, key)
}

// PublicURL joins a public base URL and a key, escaping each key segment.
func PublicURL(baseURL, key string) string {
	if baseURL == "" || key == "" {
		return ""
	}
	return strings.TrimRight(baseURL, "/") + "/" + escapeKey(key)
}

// escapeKey percent-encodes each path segment of an object key for an
// address and for the x-amz-copy-source header, while keeping the separators.
func escapeKey(key string) string {
	escaped := ""
	for i, segment := range splitKey(key) {
		if i > 0 {
			escaped += "/"
		}
		escaped += url.PathEscape(segment)
	}
	return escaped
}

func splitKey(key string) []string {
	var segments []string
	start := 0
	for i := 0; i < len(key); i++ {
		if key[i] == '/' {
			segments = append(segments, key[start:i])
			start = i + 1
		}
	}
	return append(segments, key[start:])
}
