package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

const (
	recordedAnswer  = "voice/0f0f0f0f-0000-4000-8000-000000000001/0123456789abcdef01234567/answer.mp3"
	publishedAnswer = "answers/0123456789abcdef0123456789abcdef/answer.mp3"
)

// countingTransport answers everything with yes and remembers what was asked.
type countingTransport struct{ asked []string }

func (c *countingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	c.asked = append(c.asked, request.Method+" "+request.URL.Path)
	answer := &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Header: http.Header{"Content-Length": {"5"}}, ContentLength: 5, Body: http.NoBody, Request: request}
	if request.Method == http.MethodPut {
		answer.Header, answer.ContentLength = http.Header{}, -1
		answer.Body = io.NopCloser(strings.NewReader("<CopyObjectResult></CopyObjectResult>"))
	}
	return answer, nil
}

// FR-021: what is copied to the public is a prepared recording and nothing else,
// and where it goes says nothing of where it came from.
func TestOnlyAPreparedRecordingBecomesPublic(t *testing.T) {
	folder := strings.TrimSuffix(recordedAnswer, "answer.mp3")
	for _, wrong := range [][2]string{
		{"", publishedAnswer}, {"quarantine/a/recording.webm", publishedAnswer}, {folder + "answer.ogg", publishedAnswer}, {folder, publishedAnswer},
		{folder + "../answer.mp3", publishedAnswer}, {"/" + recordedAnswer, publishedAnswer}, {recordedAnswer + "\n", publishedAnswer},
		{recordedAnswer, ""}, {recordedAnswer, recordedAnswer}, {recordedAnswer, "media/a/answer.mp3"}, {recordedAnswer, "answers/answer.mp3"},
		{recordedAnswer, strings.ToUpper(publishedAnswer)}, {recordedAnswer, "answers/0123456789abcdef0123456789abcdef/../answer.mp3"}, {recordedAnswer, publishedAnswer + "\n"},
	} {
		asked := &countingTransport{}
		if err := stubbornClient(asked).CopyAnswerToPublic(context.Background(), wrong[0], wrong[1]); err == nil || len(asked.asked) != 0 {
			t.Errorf("%q to %q: %v, asked for %v", wrong[0], wrong[1], err, asked.asked)
		}
	}
	asked := &countingTransport{}
	if err := stubbornClient(asked).CopyAnswerToPublic(context.Background(), recordedAnswer, publishedAnswer); err != nil || len(asked.asked) != 3 || asked.asked[1] != "PUT /public/"+publishedAnswer {
		t.Errorf("a recording: %v, asked for %v", err, asked.asked)
	}
	var client Client
	if err := client.CopyAnswerToPublic(context.Background(), recordedAnswer, publishedAnswer); !errors.Is(err, ErrPublicBucketNotConfigured) {
		t.Errorf("without a public bucket: %v", err)
	}
}

func TestOnlyPublicFilesAreDeletedOneByOne(t *testing.T) {
	for key, allowed := range map[string]bool{
		publishedAnswer: true, "media/a/b.mp3": true,
		recordedAnswer: false, "answers/": false, "answers/0123456789abcdef0123456789abcdef/": false, "answers/x/answer.mp3": false,
		"/" + publishedAnswer: false, publishedAnswer + "\n": false, "": false,
	} {
		asked := &countingTransport{}
		if err := stubbornClient(asked).DeletePublicObject(context.Background(), key); (err == nil) != allowed || (len(asked.asked) == 1) != allowed {
			t.Errorf("%q: %v, asked for %v", key, err, asked.asked)
		}
	}
}
