//go:build integration

package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// contentDeadlines notes how much time each query of the content service was
// given. No query before the service, for the session or the limits, names
// lessons or series.
type contentDeadlines struct {
	mu    sync.Mutex
	given []time.Duration // -1: no end
}

func (d *contentDeadlines) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "series") || strings.Contains(data.SQL, "items") {
		given := time.Duration(-1)
		if deadline, ok := ctx.Deadline(); ok {
			given = time.Until(deadline)
		}
		d.mu.Lock()
		d.given = append(d.given, given)
		d.mu.Unlock()
	}
	return ctx
}

func (*contentDeadlines) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (d *contentDeadlines) take() []time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	given := d.given
	d.given = nil
	return given
}

// The proxy gives up after 30 seconds, so what an admin asks of YouTube has to
// end before that, on each of these routes.
func TestYouTubeRoutesEndBeforeTheProxyDoes(t *testing.T) {
	config := freshHTTPAdmissionPool(t).Config()
	deadlines := &contentDeadlines{}
	config.ConnConfig.Tracer = deadlines
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	h := newYouTubeHTTPOn(t, "test-key", pool)

	const unknown = "/series/00000000-0000-0000-0000-000000000000"
	for path, status := range map[string]int{
		"/youtube/confirm-missing":   http.StatusOK,
		unknown + "/sync":            http.StatusNotFound,
		unknown + "/confirm-missing": http.StatusNotFound,
	} {
		t.Run(path, func(t *testing.T) {
			payload := `{"expected":1}`
			if strings.HasSuffix(path, "/sync") {
				payload = ""
			}
			deadlines.take()
			h.want(http.MethodPost, path, payload, status, "")
			given := deadlines.take()
			if len(given) == 0 {
				t.Fatal("the service asked the database nothing")
			}
			for _, left := range given {
				if left < 0 || left > 25*time.Second {
					t.Errorf("a query of the service had %v, want at most 25s", left)
				}
			}
		})
	}
}
