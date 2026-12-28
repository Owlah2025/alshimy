package storage

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// listedTransport is two buckets: the public one in two pages, the private one in
// one, or refused.
type listedTransport struct{ refuses string }

func (l listedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	bucket := strings.Trim(request.URL.Path, "/")
	page := request.URL.Query().Get("continuation-token")
	answer, status := "", http.StatusOK
	switch {
	case bucket == l.refuses:
		status, answer = http.StatusForbidden, `<Error><Code>AccessDenied</Code></Error>`
	case bucket == "private":
		answer = `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>a</Key><Size>5000000000</Size></Contents></ListBucketResult>`
	case page == "":
		answer = `<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>2</NextContinuationToken>` +
			`<Contents><Key>a</Key><Size>100</Size></Contents><Contents><Key>b</Key><Size>20</Size></Contents></ListBucketResult>`
	default:
		answer = `<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>c</Key><Size>3</Size></Contents></ListBucketResult>`
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{"Content-Type": []string{"application/xml"}},
		Body: io.NopCloser(strings.NewReader(answer)), ContentLength: int64(len(answer)), Request: request,
	}, nil
}

func TestSizesOfBothBuckets(t *testing.T) {
	sizes := func(refuses string) (int64, int64, error) {
		return stubbornClient(listedTransport{refuses}).Sizes(context.Background())
	}
	if public, private, err := sizes(""); err != nil || public != 123 || private != 5000000000 {
		t.Errorf("%d and %d bytes, %v; want 123 and 5000000000", public, private, err)
	}
	// A part of the sum would look like the whole one.
	for _, bucket := range []string{"public", "private"} {
		if public, private, err := sizes(bucket); err == nil || public != 0 || private != 0 {
			t.Errorf("%s refuses: %d and %d bytes, %v", bucket, public, private, err)
		}
	}
}
