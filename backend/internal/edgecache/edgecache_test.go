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
	"github.com/Owlah2025/alshimy/backend/internal/media"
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
func (s *steps) DeletePublicFolders(_ context.Context, folders ...string) ([]string, error) {
	s.log = append(s.log, "delete "+strings.Join(folders, " "))
	if s.deleteFails != nil {
		return folders[1:], s.deleteFails
	}
	return folders, nil
}
func (s *steps) DeleteMultipartObject(context.Context, string, string) error { return nil }
func (s *steps) DeletePrefix(context.Context, string) error                  { return nil }
func (s *steps) PublicURL(key string) string                                 { return storage.PublicURL(s.base, key) }
func (s *steps) Clear(_ context.Context, address string) error {
	s.log = append(s.log, "clear "+address)
	return s.notClear
}

func (s *steps) ClearFolders(_ context.Context, addresses ...string) error {
	s.log = append(s.log, "clear "+strings.Join(addresses, " "))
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

// The request of specs/005-own-video/contracts/media-pipeline.md, word for word.
func TestClearFoldersAsksForEverythingBelowThem(t *testing.T) {
	var got map[string]any
	var asked atomic.Int32
	edge := client(t, func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		_ = json.NewDecoder(r.Body).Decode(&got)
		_, _ = io.WriteString(w, `{"success":true,"errors":[]}`)
	})
	if err := edge.ClearFolders(context.Background(), mediaBase+"/media/a/", mediaBase+"/media/b/"); err != nil {
		t.Fatalf("clearing: %v", err)
	}
	want := map[string]any{"prefixes": []any{"media.alshimy.example/media/a/", "media.alshimy.example/media/b/"}}
	if !reflect.DeepEqual(got, want) || asked.Load() != 1 {
		t.Fatalf("asked %d times, body = %v, want %v", asked.Load(), got, want)
	}
	// Without its last stroke or its path an address would clear other films.
	for _, address := range []string{"", "https://media.alshimy.example/", "https://media.alshimy.example", mediaBase + "/media/a", mediaBase + "/media/a/b", mediaBase + "/media/", "/media/a/"} {
		if err := edge.ClearFolders(context.Background(), address); err == nil {
			t.Errorf("%q was cleared", address)
		}
	}
	if err := edge.ClearFolders(context.Background()); err != nil {
		t.Errorf("nothing to clear: %v", err)
	}
	if asked.Load() != 1 {
		t.Errorf("asked %d times", asked.Load())
	}
}

// The free plan takes 100 folders in a request and 5 requests a minute.
func TestClearFoldersKeepsToTheLimits(t *testing.T) {
	if 5*foldersGap < time.Minute || foldersInOne != 100 {
		t.Fatalf("a request every %s with %d folders", foldersGap, foldersInOne)
	}
	var sizes []int
	var times []time.Time
	edge := client(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Prefixes []string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		sizes, times = append(sizes, len(body.Prefixes)), append(times, time.Now())
		_, _ = io.WriteString(w, `{"success":true}`)
	})
	if edge.gap != foldersGap {
		t.Fatalf("the client waits %s", edge.gap)
	}
	edge.gap = 60 * time.Millisecond
	addresses := make([]string, 201)
	for i := range addresses {
		addresses[i] = fmt.Sprintf("%s/media/%d/", mediaBase, i)
	}
	if err := edge.ClearFolders(context.Background(), addresses...); err != nil {
		t.Fatal(err)
	}
	// A call of its own waits too.
	if err := edge.ClearFolders(context.Background(), addresses[0]); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sizes, []int{100, 100, 1, 1}) {
		t.Fatalf("folders in each request = %v", sizes)
	}
	for i := 1; i < len(times); i++ {
		if gap := times[i].Sub(times[i-1]); gap < 50*time.Millisecond {
			t.Errorf("request %d came after %s", i+1, gap)
		}
	}
	edge.gap = time.Hour
	_ = edge.ClearFolders(context.Background(), addresses[0])
	stopped, stop := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer stop()
	if err := edge.ClearFolders(stopped, addresses[0]); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("waiting while the worker stops = %v", err)
	}
}

func TestClearFoldersStopsAtARefusal(t *testing.T) {
	edge := client(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"success":false,"errors":[{"message":"bad `+token+`"}]}`)
	})
	if err := edge.ClearFolders(context.Background(), mediaBase+"/media/a/"); !errors.Is(err, ErrNotCleared) || strings.Contains(err.Error(), token) {
		t.Fatalf("error = %v", err)
	}
}

// The storage alone would leave a year of copies at Cloudflare. This fails when
// Store lets a call for folders through to the storage it wraps (research R11).
func TestFoldersGoFirstAndTheirCopiesAfter(t *testing.T) {
	const one, two = "media/a/", "media/b/"
	deleted := "delete " + one + " " + two
	broken := errors.New("broken")
	for name, test := range map[string]struct {
		steps steps
		want  []string
		gone  []string
		fails bool
	}{
		"both work":              {steps{base: mediaBase}, []string{deleted, "clear " + mediaBase + "/" + one + " " + mediaBase + "/" + two}, []string{one, two}, false},
		"one folder is not gone": {steps{base: mediaBase, deleteFails: broken}, []string{deleted, "clear " + mediaBase + "/" + two}, []string{two}, true},
		"the copies are kept":    {steps{base: mediaBase, notClear: broken}, []string{deleted, "clear " + mediaBase + "/" + one + " " + mediaBase + "/" + two}, nil, true},
		"no public address":      {steps{}, []string{deleted}, nil, true},
	} {
		t.Run(name, func(t *testing.T) {
			var store media.RetiredFileStore = NewStore(&test.steps, &test.steps)
			gone, err := store.DeletePublicFolders(context.Background(), one, two)
			if (err != nil) != test.fails || !reflect.DeepEqual(test.steps.log, test.want) || !reflect.DeepEqual(gone, test.gone) {
				t.Fatalf("did %v, gone %v, returned %v", test.steps.log, gone, err)
			}
		})
	}
}
