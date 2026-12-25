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
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/media"
)

const (
	timeout   = 10 * time.Second
	maxAnswer = 64 << 10
	// Cloudflare takes 100 folders in one request and 5 such requests a minute.
	foldersInOne = 100
	foldersGap   = 12 * time.Second
)

// ErrNotCleared means that Cloudflare did not confirm. The next hourly run asks
// again. It says nothing more, because the request holds the token.
var ErrNotCleared = errors.New("the edge did not confirm that the copies were cleared")

// Cloudflare clears addresses and folders of one zone.
type Cloudflare struct {
	endpoint string
	token    config.Secret
	origin   string
	client   *http.Client

	gap         time.Duration
	folders     sync.Mutex // held by the one request for folders at a time
	nextFolders time.Time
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
		gap:      foldersGap,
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
	return c.ask(ctx, map[string][]any{
		"files": {address, variant{URL: address, Headers: map[string]string{"Origin": c.origin}}},
	})
}

// ClearFolders removes the stored copies of everything below these addresses.
// It waits its turn, so that a minute never sees more requests than Cloudflare
// takes. The first refusal ends it.
func (c *Cloudflare) ClearFolders(ctx context.Context, addresses ...string) error {
	prefixes := make([]string, len(addresses))
	for i, address := range addresses {
		folder, err := url.Parse(address)
		if err != nil || folder.Host == "" || !strings.HasSuffix(folder.Path, "/") || strings.Count(folder.Path, "/") < 3 {
			return errors.New("clearing needs the whole address of a folder")
		}
		prefixes[i] = folder.Host + folder.EscapedPath()
	}
	for some := range slices.Chunk(prefixes, foldersInOne) {
		if err := c.clearSome(ctx, some); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cloudflare) clearSome(ctx context.Context, prefixes []string) error {
	c.folders.Lock()
	defer c.folders.Unlock()
	turn := time.NewTimer(time.Until(c.nextFolders))
	defer turn.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-turn.C:
	}
	defer func() { c.nextFolders = time.Now().Add(c.gap) }()
	return c.ask(ctx, map[string][]string{"prefixes": prefixes})
}

func (c *Cloudflare) ask(ctx context.Context, what any) error {
	body, err := json.Marshal(what)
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

// Clearer removes the stored copies of an address, or of all below addresses.
type Clearer interface {
	Clear(ctx context.Context, address string) error
	ClearFolders(ctx context.Context, addresses ...string) error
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

// DeletePublicFolders deletes the folders of films and clears everything below
// their addresses. Only a folder of which both is confirmed counts as gone.
func (s *Store) DeletePublicFolders(ctx context.Context, folders ...string) ([]string, error) {
	gone, err := s.Files.DeletePublicFolders(ctx, folders...)
	if len(gone) == 0 {
		return nil, err
	}
	addresses := make([]string, len(gone))
	for i, folder := range gone {
		if addresses[i] = s.PublicURL(folder); addresses[i] == "" {
			return nil, errors.Join(err, errors.New("a published folder has no public address to clear"))
		}
	}
	if notCleared := s.edge.ClearFolders(ctx, addresses...); notCleared != nil {
		return nil, errors.Join(err, fmt.Errorf("clearing the stored copies of %d folders: %w", len(gone), notCleared))
	}
	return gone, err
}
