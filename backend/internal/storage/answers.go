package storage

import (
	"context"
	"fmt"
	"net/url"
	"regexp"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

var (
	// answerRecording is a prepared recording in the private storage. Each try to
	// prepare one has a folder of its own, so no file there is written twice.
	answerRecording = regexp.MustCompile(`\Avoice/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{24}/answer\.mp3\z`)
	// publicAnswer is the copy that everybody hears while the answer is published
	// (spec 006, research R9). Its name says nothing of the private one.
	publicAnswer = regexp.MustCompile(`\Aanswers/[0-9a-f]{32}/answer\.mp3\z`)
)

// answerCacheControl keeps a published answer in Cloudflare like every file, whose
// copy there is cleared when the answer is taken back. Nobody can clear a browser,
// so that one asks again after five minutes (SC-010).
const answerCacheControl = "public, max-age=300, s-maxage=31536000"

// CopyAnswerToPublic copies a prepared recording to its public address, and checks
// that it arrived whole. Nothing goes with it but its type.
func (c *Client) CopyAnswerToPublic(ctx context.Context, privateKey, publicKey string) error {
	if c.publicBucket == "" {
		return ErrPublicBucketNotConfigured
	}
	if !answerRecording.MatchString(privateKey) || !publicAnswer.MatchString(publicKey) {
		return fmt.Errorf("refusing to copy %q to %q, which are no recordings of an answer", privateKey, publicKey)
	}
	source, err := c.s3.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(c.bucket), Key: aws.String(privateKey)})
	if err != nil {
		return copySourceError(privateKey, publicKey, err)
	}
	if _, err := c.s3.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket: aws.String(c.publicBucket), Key: aws.String(publicKey),
		CopySource:  aws.String(url.PathEscape(c.bucket) + "/" + escapeKey(privateKey)),
		ContentType: aws.String("audio/mpeg"), CacheControl: aws.String(answerCacheControl),
		MetadataDirective: types.MetadataDirectiveReplace,
	}); err != nil {
		return copySourceError(privateKey, publicKey, err)
	}
	return c.checkPublicSize(ctx, publicKey, aws.ToInt64(source.ContentLength))
}
