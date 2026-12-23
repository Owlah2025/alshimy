package edgecache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

const (
	zone      = "0123456789abcdef0123456789abcdef"
	token     = "a-token-that-must-not-be-seen"
	site      = "https://alshimy.example"
	mediaBase = "https://media.alshimy.example"
	key       = "media/a/ملف 1.mp3"
)

func settings(t *testing.T, endpoint string) config.EdgePurgeSettings {
	t.Helper()
	cfg, err := config.LoadFrom(config.MapLookup(map[string]string{
		"APP_ENV": "development", "SERVICE_ROLE": "worker", "REDIS_ADDR": "localhost:6379",
		"S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "alshimy-test",
		"EDGE_PURGE_MODE": "cloudflare", "CLOUDFLARE_ZONE_ID": zone, "EDGE_PURGE_ENDPOINT": endpoint,
	}), config.MapSecretResolver{
		"DATABASE_URL": "postgres://x", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b", "CLOUDFLARE_PURGE_TOKEN": token,
	})
	if err != nil {
		t.Fatalf("loading the worker's settings: %v", err)
	}
	return cfg.EdgePurge()
}

func client(t *testing.T, handler http.HandlerFunc) *Cloudflare {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	edge, err := NewCloudflare(settings(t, server.URL), site)
	if err != nil {
		t.Fatalf("building the client: %v", err)
	}
	return edge
}

// The request of specs/009-deployment/contracts/edge.md, word for word.
func TestClearAsksForBothCopiesOfTheAddress(t *testing.T) {
	address := storage.PublicURL(mediaBase, key)
	var got map[string]any
	var method, path, authorization string
	edge := client(t, func(w http.ResponseWriter, r *http.Request) {
		method, path, authorization = r.Method, r.URL.Path, r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{"success":true,"errors":[]}`)
	})
	if err := edge.Clear(context.Background(), address); err != nil {
		t.Fatalf("clearing: %v", err)
	}
	if method != http.MethodPost || path != "/zones/"+zone+"/purge_cache" || authorization != "Bearer "+token {
		t.Fatalf("asked %s %s", method, path)
	}
	want := map[string]any{"files": []any{
		address,
		map[string]any{"url": address, "headers": map[string]any{"Origin": site}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v, want %v", got, want)
	}
}

func TestEveryOtherAnswerIsAFailureThatSaysNothing(t *testing.T) {
	answers := map[string]http.HandlerFunc{
		"refused with status 200": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"success":false,"errors":[{"message":"bad `+token+`"}]}`)
		},
		"success with another status": func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"success":true}`)
		},
		"no JSON":  func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "<html>") },
		"empty":    func(http.ResponseWriter, *http.Request) {},
		"redirect": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/elsewhere", http.StatusFound) },
		"cut off":  func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			var asked atomic.Int32
			edge := client(t, func(w http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				answer(w, r)
			})
			err := edge.Clear(context.Background(), "https://media.alshimy.example/media/a.mp3")
			if !errors.Is(err, ErrNotCleared) || strings.Contains(err.Error(), token) {
				t.Fatalf("error = %v", err)
			}
			if asked.Load() != 1 {
				t.Fatalf("asked %d times; the hourly run is what repeats", asked.Load())
			}
		})
	}
}

func TestClearGivesUpWhenNobodyAnswers(t *testing.T) {
	release := make(chan struct{})
	edge := client(t, func(http.ResponseWriter, *http.Request) { <-release })
	defer close(release)
	if edge.client.Timeout != 10*time.Second {
		t.Fatalf("it waits %s, and the contract says 10 seconds", edge.client.Timeout)
	}
	edge.client.Timeout = 20 * time.Millisecond
	if err := edge.Clear(context.Background(), mediaBase+"/media/a.mp3"); !errors.Is(err, ErrNotCleared) {
		t.Fatalf("error = %v", err)
	}
}

func TestTheClientDoesNotPrintItsToken(t *testing.T) {
	edge := client(t, func(http.ResponseWriter, *http.Request) {})
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
		if printed := fmt.Sprintf(verb, edge); printed != "edgecache.Cloudflare" {
			t.Errorf("%s prints %q", verb, printed)
		}
	}
}

func TestNoClientWithoutItsSettings(t *testing.T) {
	if _, err := NewCloudflare(config.EdgePurgeSettings{}, site); err == nil {
		t.Error("built without settings")
	}
	if _, err := NewCloudflare(settings(t, "http://localhost:1"), ""); err == nil {
		t.Error("built without the site's address")
	}
}

// steps writes down what is asked, in order.
type steps struct {
	log                   []string
	deleteFails, notClear error
	base                  string
}

func (s *steps) DeletePublicObject(_ context.Context, key string) error {
	s.log = append(s.log, "delete "+key)
	return s.deleteFails
}
func (s *steps) DeleteMultipartObject(context.Context, string, string) error { return nil }
func (s *steps) PublicURL(key string) string                                 { return storage.PublicURL(s.base, key) }
func (s *steps) Clear(_ context.Context, address string) error {
	s.log = append(s.log, "clear "+address)
	return s.notClear
}

func TestTheFileGoesFirstAndItsCopiesAfter(t *testing.T) {
	deleted, cleared := "delete media/a.mp3", "clear "+mediaBase+"/media/a.mp3"
	broken := errors.New("broken")
	for name, test := range map[string]struct {
		steps steps
		want  []string
		fails bool
	}{
		"both work":               {steps{base: mediaBase}, []string{deleted, cleared}, false},
		"the file is not deleted": {steps{base: mediaBase, deleteFails: broken}, []string{deleted}, true},
		"the copies are kept":     {steps{base: mediaBase, notClear: broken}, []string{deleted, cleared}, true},
		"no public address":       {steps{}, []string{deleted}, true},
	} {
		t.Run(name, func(t *testing.T) {
			err := NewStore(&test.steps, &test.steps).DeletePublicObject(context.Background(), "media/a.mp3")
			if (err != nil) != test.fails || !reflect.DeepEqual(test.steps.log, test.want) {
				t.Fatalf("did %v and returned %v", test.steps.log, err)
			}
		})
	}
}
