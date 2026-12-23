// Package edgecache makes a deleted file disappear from Cloudflare's copies too
// (spec 009, FR-032).
//
// The file is deleted first and its address cleared after. The other way round,
// a visitor in between would have Cloudflare keep it for another year.
package edgecache

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/media"
)

const (
	timeout   = 10 * time.Second
	maxAnswer = 64 << 10
)

// ErrNotCleared means that Cloudflare did not confirm. The next hourly run asks
// again. It says nothing more, because the request holds the token.
var ErrNotCleared = errors.New("the edge did not confirm that the copies were cleared")

// Cloudflare clears single addresses of one zone.
type Cloudflare struct {
	endpoint string
	token    config.Secret
	origin   string
	client   *http.Client
}

// NewCloudflare builds the client. publicOrigin is the site's address: requests
// that carry it as their Origin have a stored copy of their own.
func NewCloudflare(settings config.EdgePurgeSettings, publicOrigin string) (*Cloudflare, error) {
	if settings.Mode() != config.EdgePurgeCloudflare || settings.ZoneID() == "" || settings.Token().IsEmpty() {
		return nil, errors.New("clearing the edge is not configured")
	}
	if site, err := url.Parse(publicOrigin); err != nil || site.Host == "" {
		return nil, errors.New("clearing the edge needs the site's address")
	}
	return &Cloudflare{
		endpoint: settings.Endpoint() + "/zones/" + settings.ZoneID() + "/purge_cache",
		token:    settings.Token(),
		origin:   publicOrigin,
		client: &http.Client{
			Timeout: timeout,
			// The address is fixed. A redirect is no confirmation.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Format keeps the token out of every way to print the client: fmt reads an
// unexported field without asking its own redaction.
func (*Cloudflare) Format(state fmt.State, _ rune) {
	_, _ = io.WriteString(state, "edgecache.Cloudflare")
}

type variant struct {
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

// Clear removes both stored copies of one address.
func (c *Cloudflare) Clear(ctx context.Context, address string) error {
	body, err := json.Marshal(map[string][]any{
		"files": {address, variant{URL: address, Headers: map[string]string{"Origin": c.origin}}},
	})
	if err != nil {
		return ErrNotCleared
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return ErrNotCleared
	}
	request.Header.Set("Content-Type", "application/json")
	// alshimy:cloudflare-token-boundary — read into this header and nowhere else.
	request.Header.Set("Authorization", "Bearer "+c.token.Expose())
	response, err := c.client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrNotCleared
	}
	defer func() { _ = response.Body.Close() }()
	var answer struct {
		Success bool `json:"success"`
	}
	// A refusal can come with status 200, so both are asked.
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer); err != nil ||
		response.StatusCode != http.StatusOK || !answer.Success {
		return ErrNotCleared
	}
	return nil
}

// Files is where published files are, by the key they were published under.
type Files interface {
	media.RetiredFileStore
	PublicURL(key string) string
}

// Clearer removes the stored copies of an address.
type Clearer interface {
	Clear(ctx context.Context, address string) error
}

// Store deletes published files and then their stored copies.
type Store struct {
	Files
	edge Clearer
}

// NewStore wraps files, so that a file is only finished once its copies are gone.
func NewStore(files Files, edge Clearer) *Store { return &Store{Files: files, edge: edge} }

// DeletePublicObject deletes the file and clears its address. An error of either
// step leaves the file unfinished, and both are repeated: deleting a file that
// is gone is no error.
func (s *Store) DeletePublicObject(ctx context.Context, publicKey string) error {
	if err := s.Files.DeletePublicObject(ctx, publicKey); err != nil {
		return err
	}
	address := s.PublicURL(publicKey)
	if address == "" {
		return errors.New("a published file has no public address to clear")
	}
	if err := s.edge.Clear(ctx, address); err != nil {
		return fmt.Errorf("clearing the stored copies of %q: %w", publicKey, err)
	}
	return nil
}
