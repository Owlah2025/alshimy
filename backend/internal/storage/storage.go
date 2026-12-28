// Package storage wraps an S3-compatible object store (MinIO locally, S3/R2 in
// production) and signs the addresses an upload is sent to. Nothing outside
// this package should construct S3 keys or talk to the SDK directly. Stored
// object identities are opaque: legacy values are provider VersionIds, while
// etag:<quoted-etag> values use If-Match for providers without historical
// VersionId reads.
package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	s3types "github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type Client struct {
	s3      *s3.Client
	presign *s3.PresignClient
	bucket  string
	// etagIdentity records objects by strong ETag even when the provider also
	// returns x-amz-version-id. Cloudflare R2 returns a version id but answers
	// every versioned HEAD/GET with 501 NotImplemented, so a recorded R2
	// version id can never be read back. The browser PUT path made the same
	// choice in 62fc5b1; multipart completion must agree with it.
	etagIdentity bool

	// publicBucket and publicBaseURL describe the bucket that serves
	// validated, published media (spec 002). Both are empty when the process
	// does not publish media.
	publicBucket  string
	publicBaseURL string
}

type Options struct {
	Endpoint        string
	PresignEndpoint string
	AccessKey       string
	SecretKey       string
	Bucket          string
	Region          string
	UsePathStyle    bool
	// ETagObjectIdentity forces ETag identities. It is implied for a Cloudflare
	// R2 endpoint.
	ETagObjectIdentity bool
	// PublicBucket and PublicBaseURL name the public media bucket and the
	// address it is served from (S3_PUBLIC_BUCKET, PUBLIC_MEDIA_BASE_URL).
	PublicBucket  string
	PublicBaseURL string
}

// isCloudflareR2Endpoint mirrors the browser rule in media-upload.ts.
func isCloudflareR2Endpoint(endpoint string) bool {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return false
	}
	return strings.HasSuffix(strings.ToLower(parsed.Hostname()), ".r2.cloudflarestorage.com")
}

func New(ctx context.Context, opts Options) (*Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(opts.Region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(opts.AccessKey, opts.SecretKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("loading aws config: %w", err)
	}

	s3Client := newS3Client(cfg, opts.Endpoint, opts.UsePathStyle)
	presignEndpoint := opts.PresignEndpoint
	if presignEndpoint == "" {
		presignEndpoint = opts.Endpoint
	}
	presignClient := newS3Client(cfg, presignEndpoint, opts.UsePathStyle)

	return &Client{
		s3:            s3Client,
		presign:       s3.NewPresignClient(presignClient),
		bucket:        opts.Bucket,
		etagIdentity:  opts.ETagObjectIdentity || isCloudflareR2Endpoint(opts.Endpoint),
		publicBucket:  opts.PublicBucket,
		publicBaseURL: strings.TrimRight(opts.PublicBaseURL, "/"),
	}, nil
}

func newS3Client(cfg aws.Config, endpoint string, usePathStyle bool) *s3.Client {
	return s3.NewFromConfig(cfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = aws.String(endpoint)
		}
		o.UsePathStyle = usePathStyle
	})
}

// CheckBucket verifies that the configured private bucket is reachable with
// the injected credentials without reading or writing an object.
func (c *Client) CheckBucket(ctx context.Context) error {
	_, err := c.s3.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(c.bucket)})
	if err != nil {
		return fmt.Errorf("checking storage bucket: %w", err)
	}
	return nil
}

// PresignPutURL returns a time-limited URL the caller can PUT a file's bytes
// directly to (the admin's browser), bypassing the API server.
func (c *Client) PresignPutURL(ctx context.Context, key, contentType string, expiry time.Duration) (string, error) {
	req, err := c.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	}, s3.WithPresignExpires(expiry))
	if err != nil {
		return "", fmt.Errorf("presigning PUT for %q: %w", key, err)
	}
	return req.URL, nil
}

// HeadObject reports whether an object exists and its size, used by
// CompleteUpload to verify the admin's direct-to-storage PUT actually
// landed before enqueuing processing.
func (c *Client) HeadObject(ctx context.Context, key string) (sizeBytes int64, exists bool, err error) {
	return c.HeadObjectVersion(ctx, key, "")
}

// HeadObjectVersion verifies the exact provider object identity. A non-empty
// identity is never silently replaced by the current object at the same key.
func (c *Client) HeadObjectVersion(ctx context.Context, key, objectVersion string) (sizeBytes int64, exists bool, err error) {
	identity, err := parseObjectIdentity(objectVersion)
	if err != nil {
		return 0, false, fmt.Errorf("parsing object identity for %q: %w", key, err)
	}
	input := &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}
	identity.applyHead(input)
	out, err := c.s3.HeadObject(ctx, input)
	if err != nil {
		return 0, false, fmt.Errorf("heading object %q with %s identity: %w", key, identity.kind, err)
	}
	return aws.ToInt64(out.ContentLength), true, nil
}

// PutObject uploads bytes directly — used by workers writing HLS renditions
// produced locally by ffmpeg back up to storage.
func (c *Client) PutObject(ctx context.Context, key string, body []byte, contentType string) error {
	_, err := c.s3.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(body),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return fmt.Errorf("putting object %q: %w", key, err)
	}
	return nil
}

// DeletePrefix removes derived worker output after a failed or timed-out media
// operation. Callers provide only a media-owned prefix; source quarantine
// objects are never removed through this helper.
func (c *Client) DeletePrefix(ctx context.Context, prefix string) error {
	return c.deletePrefix(ctx, c.bucket, prefix)
}

func (c *Client) deletePrefix(ctx context.Context, bucket, prefix string) error {
	var kept []string
	paginator := s3.NewListObjectsV2Paginator(c.s3, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return fmt.Errorf("listing objects below %q: %w", prefix, err)
		}
		if len(page.Contents) == 0 {
			continue
		}
		objects := make([]s3types.ObjectIdentifier, 0, len(page.Contents))
		for _, object := range page.Contents {
			objects = append(objects, s3types.ObjectIdentifier{Key: object.Key})
		}
		out, err := c.s3.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(bucket),
			Delete: &s3types.Delete{Objects: objects, Quiet: aws.Bool(true)},
		})
		if err != nil {
			return fmt.Errorf("deleting objects below %q: %w", prefix, err)
		}
		// The storage answers 200 also when it keeps some of them.
		for _, refused := range out.Errors {
			kept = append(kept, aws.ToString(refused.Key))
		}
	}
	if len(kept) > 0 {
		return &NotDeletedError{Keys: kept}
	}
	return nil
}

// Sizes adds up what the public and the private bucket hold. It lists them, at a
// thousand files a call.
func (c *Client) Sizes(ctx context.Context) (public, private int64, err error) {
	if public, err = c.size(ctx, c.publicBucket); err != nil {
		return 0, 0, err
	}
	if private, err = c.size(ctx, c.bucket); err != nil {
		return 0, 0, err
	}
	return public, private, nil
}

func (c *Client) size(ctx context.Context, bucket string) (int64, error) {
	var bytes int64
	paginator := s3.NewListObjectsV2Paginator(c.s3, &s3.ListObjectsV2Input{Bucket: aws.String(bucket)})
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return 0, fmt.Errorf("adding up the files of a bucket: %w", err)
		}
		for _, object := range page.Contents {
			bytes += aws.ToInt64(object.Size)
		}
	}
	return bytes, nil
}

// NotDeletedError names the files that the storage refused to delete.
type NotDeletedError struct{ Keys []string }

func (e *NotDeletedError) Error() string {
	return fmt.Sprintf("the storage kept %d files, the first is %q", len(e.Keys), e.Keys[0])
}

// DownloadObject fetches an object's full bytes, for small objects. For large
// binary objects (raw uploads), use DownloadToFile instead.
func (c *Client) DownloadObject(ctx context.Context, key string) ([]byte, error) {
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("getting object %q: %w", key, err)
	}
	defer out.Body.Close()
	return io.ReadAll(out.Body)
}

// DownloadPrefix reads only the first maxBytes of an object. Media completion
// uses this to inspect content signatures before accepting a direct upload;
// the declared MIME type and filename are not sufficient evidence.
func (c *Client) DownloadPrefix(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
	return c.DownloadPrefixVersion(ctx, key, "", maxBytes)
}

func (c *Client) DownloadPrefixVersion(ctx context.Context, key, objectVersion string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("prefix size must be positive")
	}
	identity, err := parseObjectIdentity(objectVersion)
	if err != nil {
		return nil, fmt.Errorf("parsing object identity for %q: %w", key, err)
	}
	input := &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
		Range:  aws.String(fmt.Sprintf("bytes=0-%d", maxBytes-1)),
	}
	identity.applyGet(input)
	out, err := c.s3.GetObject(ctx, input)
	if err != nil {
		return nil, fmt.Errorf("getting object prefix %q with %s identity: %w", key, identity.kind, err)
	}
	defer out.Body.Close()
	return io.ReadAll(io.LimitReader(out.Body, maxBytes))
}

// ErrObjectGone reports that the exact stored object is not there any more, or
// that another one lies at its key. Asking again cannot help.
var ErrObjectGone = errors.New("the stored object is gone")

// OpenObjectVersion reads the exact stored object from the byte at offset on.
// A download that was cut goes on with it where it stopped, and never with the
// bytes of another object.
func (c *Client) OpenObjectVersion(ctx context.Context, key, objectVersion string, offset int64) (io.ReadCloser, error) {
	identity, err := parseObjectIdentity(objectVersion)
	if err != nil {
		return nil, fmt.Errorf("parsing object identity for %q: %w", key, err)
	}
	input := &s3.GetObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(key)}
	if offset > 0 {
		input.Range = aws.String(fmt.Sprintf("bytes=%d-", offset))
	}
	identity.applyGet(input)
	out, err := c.s3.GetObject(ctx, input)
	if err != nil {
		if objectGone(err) {
			return nil, fmt.Errorf("%w: %q with %s identity: %v", ErrObjectGone, key, identity.kind, err)
		}
		return nil, fmt.Errorf("reading object %q with %s identity from byte %d: %w", key, identity.kind, offset, err)
	}
	return out.Body, nil
}

// OpenObject reads an object of the private storage whole, and says how long it
// is. It is for files that are written once under a random name.
func (c *Client) OpenObject(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	out, err := c.s3.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(key)})
	if err != nil {
		if objectGone(err) {
			return nil, 0, fmt.Errorf("%w: %q: %v", ErrObjectGone, key, err)
		}
		return nil, 0, fmt.Errorf("reading object %q: %w", key, err)
	}
	if out.ContentLength == nil {
		out.Body.Close()
		return nil, 0, fmt.Errorf("reading object %q: the storage did not say how long it is", key)
	}
	return out.Body, *out.ContentLength, nil
}

// HashObjectVersion computes evidence over the exact stored object identity rather
// than accepting a client-provided digest as proof of the bytes received.
func (c *Client) HashObjectVersion(ctx context.Context, key, objectVersion string) (string, error) {
	identity, err := parseObjectIdentity(objectVersion)
	if err != nil {
		return "", fmt.Errorf("parsing object identity for %q: %w", key, err)
	}
	input := &s3.GetObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(key)}
	identity.applyGet(input)
	out, err := c.s3.GetObject(ctx, input)
	if err != nil {
		return "", fmt.Errorf("getting object %q with %s identity for hashing: %w", key, identity.kind, err)
	}
	defer out.Body.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, out.Body); err != nil {
		return "", fmt.Errorf("hashing object %q with %s identity: %w", key, identity.kind, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// DownloadToFile streams an object directly to a temp file instead of
// buffering it in memory — used by the metadata/transcode workers to pull
// multi-GB raw uploads down to local disk before shelling out to ffmpeg.
// Caller must invoke cleanup() once done with the file.
func (c *Client) DownloadToFile(ctx context.Context, key string) (path string, cleanup func(), err error) {
	return c.DownloadToFileVersion(ctx, key, "")
}

// DownloadPrefix begins the name of every file that a download makes in the
// scratch folder, so that what a killed worker left can be told from other files.
const DownloadPrefix = "alshimy-download-"

// DownloadToFileVersion streams the exact provider object identity to a temp
// file. A non-empty identity is never replaced by the current object at the
// same key.
func (c *Client) DownloadToFileVersion(ctx context.Context, key, objectVersion string) (path string, cleanup func(), err error) {
	identity, err := parseObjectIdentity(objectVersion)
	if err != nil {
		return "", nil, fmt.Errorf("parsing object identity for %q: %w", key, err)
	}
	input := &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}
	identity.applyGet(input)
	out, err := c.s3.GetObject(ctx, input)
	if err != nil {
		return "", nil, fmt.Errorf("getting object %q with %s identity: %w", key, identity.kind, err)
	}
	defer out.Body.Close()

	f, err := os.CreateTemp("", DownloadPrefix+"*")
	if err != nil {
		return "", nil, fmt.Errorf("creating temp file for %q: %w", key, err)
	}
	cleanup = func() { os.Remove(f.Name()) }

	if _, err := io.Copy(f, out.Body); err != nil {
		f.Close()
		cleanup()
		return "", nil, fmt.Errorf("streaming object %q with %s identity to disk: %w", key, identity.kind, err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("closing temp file for %q with %s identity: %w", key, identity.kind, err)
	}
	return f.Name(), cleanup, nil
}
