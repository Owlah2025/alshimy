package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// ErrCopySourceGone reports that the exact source object version no longer
// exists or no longer matches its recorded identity. Retrying cannot help.
var ErrCopySourceGone = errors.New("copy source object version is gone")

func copySourceError(sourceKey, destinationKey string, err error) error {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchKey", "NoSuchVersion", "NotFound", "PreconditionFailed":
			return fmt.Errorf("%w: copying %q to %q: %v", ErrCopySourceGone, sourceKey, destinationKey, err)
		}
	}
	return fmt.Errorf("copying object %q to %q: %w", sourceKey, destinationKey, err)
}

// SingleCopyMaxBytes is the largest object one S3 CopyObject request copies.
// Larger objects are copied part by part with UploadPartCopy.
var SingleCopyMaxBytes int64 = 5 * 1024 * 1024 * 1024

// copyPartBytes is the range each UploadPartCopy request copies. It stays well
// inside the 5 GiB part ceiling and far below the 10,000 part limit.
var copyPartBytes int64 = 1024 * 1024 * 1024

// CopyObjectVersion copies the exact stored object version at sourceKey to
// destinationKey inside the same bucket, without the bytes leaving the
// provider. The source identity is honoured exactly as for reads: a version
// id selects that version and a strong ETag must still match, so a replaced
// source is never copied silently. It returns the destination's immutable
// identity, chosen by the same rule exact reads use.
func (c *Client) CopyObjectVersion(ctx context.Context, sourceKey, sourceVersion, destinationKey, contentType string, sizeBytes int64) (string, error) {
	if sourceKey == "" || destinationKey == "" || sourceKey == destinationKey {
		return "", errors.New("copy needs distinct source and destination keys")
	}
	if sizeBytes <= 0 {
		return "", errors.New("copy needs the source size")
	}
	identity, err := parseObjectIdentity(sourceVersion)
	if err != nil {
		return "", fmt.Errorf("parsing object identity for %q: %w", sourceKey, err)
	}
	source := url.PathEscape(c.bucket) + "/" + escapeKey(sourceKey)
	var ifMatch *string
	switch identity.kind {
	case objectIdentityVersion:
		source += "?versionId=" + url.QueryEscape(identity.value)
	case objectIdentityETag:
		ifMatch = aws.String(identity.value)
	}
	if sizeBytes <= SingleCopyMaxBytes {
		if _, err := c.s3.CopyObject(ctx, &s3.CopyObjectInput{
			Bucket: aws.String(c.bucket), Key: aws.String(destinationKey),
			CopySource: aws.String(source), CopySourceIfMatch: ifMatch,
			ContentType: aws.String(contentType), MetadataDirective: types.MetadataDirectiveReplace,
		}); err != nil {
			return "", copySourceError(sourceKey, destinationKey, err)
		}
		return c.copiedObjectIdentity(ctx, destinationKey)
	}
	return c.copyObjectInParts(ctx, source, ifMatch, destinationKey, contentType, sizeBytes)
}

func (c *Client) copyObjectInParts(ctx context.Context, source string, ifMatch *string, destinationKey, contentType string, sizeBytes int64) (string, error) {
	uploadID, err := c.CreateMultipartUpload(ctx, destinationKey, contentType)
	if err != nil {
		return "", err
	}
	abort := func(cause error) (string, error) {
		_ = c.AbortMultipartUpload(context.WithoutCancel(ctx), destinationKey, uploadID)
		return "", cause
	}
	var parts []types.CompletedPart
	for start, number := int64(0), int32(1); start < sizeBytes; start, number = start+copyPartBytes, number+1 {
		end := min(start+copyPartBytes, sizeBytes) - 1
		out, err := c.s3.UploadPartCopy(ctx, &s3.UploadPartCopyInput{
			Bucket: aws.String(c.bucket), Key: aws.String(destinationKey), UploadId: aws.String(uploadID),
			PartNumber: aws.Int32(number), CopySource: aws.String(source), CopySourceIfMatch: ifMatch,
			CopySourceRange: aws.String(fmt.Sprintf("bytes=%d-%d", start, end)),
		})
		if err != nil {
			return abort(fmt.Errorf("copying part %d: %w", number, copySourceError(source, destinationKey, err)))
		}
		if out.CopyPartResult == nil || aws.ToString(out.CopyPartResult.ETag) == "" {
			return abort(fmt.Errorf("provider returned no ETag for copied part %d", number))
		}
		parts = append(parts, types.CompletedPart{PartNumber: aws.Int32(number), ETag: out.CopyPartResult.ETag})
	}
	if _, err := c.s3.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket: aws.String(c.bucket), Key: aws.String(destinationKey), UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
	}); err != nil {
		return abort(fmt.Errorf("completing copy to %q: %w", destinationKey, err))
	}
	return c.copiedObjectIdentity(ctx, destinationKey)
}

// copiedObjectIdentity reads the destination's identity back from the
// provider. The destination key is unique to one Asset Version and nothing
// else writes it, so the current object is the copy just made.
func (c *Client) copiedObjectIdentity(ctx context.Context, key string) (string, error) {
	identity, err := c.MultipartObjectIdentity(ctx, key)
	if err != nil {
		return "", fmt.Errorf("reading copied object identity for %q: %w", key, err)
	}
	if identity == "" {
		return "", fmt.Errorf("copied object %q is missing", key)
	}
	return identity, nil
}

// escapeKey percent-encodes each path segment of an object key for the
// x-amz-copy-source header while keeping the separators.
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
