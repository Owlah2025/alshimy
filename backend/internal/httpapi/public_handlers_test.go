package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/Owlah2025/alshimy/backend/internal/publicsite"
)

func TestPublicReadAnswers(t *testing.T) {
	r := gin.New()
	seen := ""
	publicRead(r.Group("/api/v1"), "/things/:slug", func(_ context.Context, request publicRequest) (gin.H, error) {
		seen = request.Param("slug") + "|" + request.Query("q")
		switch request.Param("slug") {
		case "hidden", "unknown":
			return nil, publicsite.ErrNotFound
		case "broken":
			return nil, errors.New("SECRET-connection refused by 10.0.0.1")
		}
		return gin.H{"title": "عنوان"}, nil
	})
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, newAuthenticatedRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", path, got)
		}
		if rec.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s: a public read set a cookie", path)
		}
		return rec
	}

	if rec := get("/api/v1/things/one"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "عنوان") {
		t.Fatalf("a public record: %d %s", rec.Code, rec.Body)
	}
	hidden, unknown := get("/api/v1/things/hidden"), get("/api/v1/things/unknown")
	if hidden.Code != http.StatusNotFound || hidden.Body.String() != unknown.Body.String() {
		t.Fatalf("a hidden record differs from an unknown one:\n%d %s\n%d %s", hidden.Code, hidden.Body, unknown.Code, unknown.Body)
	}
	if rec := get("/api/v1/things/broken"); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "SECRET-") {
		t.Fatalf("a failure: %d %s", rec.Code, rec.Body)
	}
	if get("/api/v1/things/a%00b%FF?q=%00%FF"); seen != "a�b�|��" {
		t.Fatalf("a read got %q, which PostgreSQL would refuse", seen)
	}
}
