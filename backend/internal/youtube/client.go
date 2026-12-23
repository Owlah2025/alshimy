package youtube

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

const (
	callTimeout     = 5 * time.Second
	maxAnswerBytes  = 4 << 20
	pageSize        = 50
	parallelDetails = 4
)

// Use is what a call is for. Each has its own place to stop (research R10).
type Use string

const (
	UseSync  Use = "sync"
	UseAdmin Use = "admin"
	UseLive  Use = "live"
)

// Meter counts units. Spend is asked before every call and refuses with an
// error whose outcome is Quota; Exhausted is told when YouTube itself says so.
type Meter interface {
	Spend(ctx context.Context, use Use) error
	Exhausted(ctx context.Context) error
}

type Options struct {
	APIKey  config.Secret
	BaseURL string
	Meter   Meter
	// HTTPClient and Timeout are for tests.
	HTTPClient *http.Client
	Timeout    time.Duration
}

type Client struct {
	key     config.Secret
	baseURL string
	meter   Meter
	http    *http.Client
}

func New(options Options) (*Client, error) {
	if options.Meter == nil {
		return nil, errors.New("youtube: a meter is required")
	}
	base, err := url.Parse(options.BaseURL)
	if err != nil || base.Host == "" {
		return nil, errors.New("youtube: the address of the API is not absolute")
	}
	client := http.Client{}
	if options.HTTPClient != nil {
		client = *options.HTTPClient
	}
	client.Timeout = options.Timeout
	if client.Timeout <= 0 {
		client.Timeout = callTimeout
	}
	// The address is fixed. Following a redirect would hand the key to whatever
	// host the answer named.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{key: options.APIKey, baseURL: options.BaseURL, meter: options.Meter, http: &client}, nil
}

// Unconnected is a client without a key. It makes no call: every question gets
// KeyRefused.
func Unconnected() *Client { return &Client{} }

// String and GoString stand in for the fields: fmt does not ask a Secret in an
// unexported field to hide itself, so printing the client would print the key.
func (c Client) String() string   { return "youtube.Client" }
func (c Client) GoString() string { return c.String() }

// Connected tells whether there is a key at all.
func (c *Client) Connected() bool { return !c.key.IsEmpty() }

// For gives the calls, counted for one use.
func (c *Client) For(use Use) *Reader { return &Reader{client: c, use: use} }

type Reader struct {
	client *Client
	use    Use
}

type thing[T any] struct {
	NextPageToken string `json:"nextPageToken"`
	Items         []T    `json:"items"`
}

// Playlist gives the name, channel and size. A private and an unknown playlist
// look the same: NotFound.
func (r *Reader) Playlist(ctx context.Context, id string) (Playlist, error) {
	type item struct {
		ID      string `json:"id"`
		Snippet struct {
			Title        string `json:"title"`
			ChannelID    string `json:"channelId"`
			ChannelTitle string `json:"channelTitle"`
		} `json:"snippet"`
		ContentDetails struct {
			ItemCount int `json:"itemCount"`
		} `json:"contentDetails"`
	}
	var answer thing[item]
	if err := r.get(ctx, "playlists", url.Values{
		"part":   {"snippet,contentDetails"},
		"id":     {id},
		"fields": {"items(id,snippet(title,channelId,channelTitle),contentDetails(itemCount))"},
	}, &answer); err != nil {
		return Playlist{}, err
	}
	if len(answer.Items) == 0 {
		return Playlist{}, &Error{Call: "playlists", Outcome: NotFound, Status: http.StatusOK}
	}
	found := answer.Items[0]
	if found.ID != id || !ValidChannelID(found.Snippet.ChannelID) {
		return Playlist{}, unreadable("playlists")
	}
	return Playlist{
		ID: id, Title: clean(found.Snippet.Title), ChannelID: found.Snippet.ChannelID,
		ChannelTitle: clean(found.Snippet.ChannelTitle), Count: found.ContentDetails.ItemCount,
	}, nil
}

type entryItem struct {
	Snippet struct {
		Position int `json:"position"`
	} `json:"snippet"`
	ContentDetails struct {
		VideoID          string `json:"videoId"`
		VideoPublishedAt string `json:"videoPublishedAt"`
	} `json:"contentDetails"`
	Status struct {
		PrivacyStatus string `json:"privacyStatus"`
	} `json:"status"`
}

// Entries reads a whole playlist. It gives all of it or an error, never a part;
// more than limit entries is ErrTooLong.
func (r *Reader) Entries(ctx context.Context, playlistID string, limit int) ([]Entry, error) {
	var entries []Entry
	for token := ""; ; {
		query := url.Values{
			"part":       {"snippet,contentDetails,status"},
			"playlistId": {playlistID},
			"maxResults": {strconv.Itoa(pageSize)},
			"fields":     {"nextPageToken,items(snippet(position),contentDetails(videoId,videoPublishedAt),status(privacyStatus))"},
		}
		if token != "" {
			query.Set("pageToken", token)
		}
		var answer thing[entryItem]
		if err := r.get(ctx, "playlistItems", query, &answer); err != nil {
			return nil, err
		}
		for _, item := range answer.Items {
			if !ValidVideoID(item.ContentDetails.VideoID) {
				return nil, unreadable("playlistItems")
			}
			entries = append(entries, Entry{
				VideoID: item.ContentDetails.VideoID, Position: item.Snippet.Position,
				Available: item.ContentDetails.VideoPublishedAt != "",
				Private:   item.Status.PrivacyStatus == string(PrivacyPrivate),
			})
		}
		if len(entries) > limit {
			return nil, ErrTooLong
		}
		if answer.NextPageToken == "" {
			return entries, nil
		}
		// A page without an entry that names another page could go on for ever.
		if len(answer.Items) == 0 || answer.NextPageToken == token {
			return nil, unreadable("playlistItems")
		}
		token = answer.NextPageToken
	}
}

// Newest gives the ids of the first entries of a playlist, at most one page.
func (r *Reader) Newest(ctx context.Context, playlistID string, count int) ([]string, error) {
	var answer thing[entryItem]
	if err := r.get(ctx, "playlistItems", url.Values{
		"part":       {"contentDetails"},
		"playlistId": {playlistID},
		"maxResults": {strconv.Itoa(min(count, pageSize))},
		"fields":     {"items(contentDetails(videoId))"},
	}, &answer); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(answer.Items))
	for _, item := range answer.Items {
		if !ValidVideoID(item.ContentDetails.VideoID) {
			return nil, unreadable("playlistItems")
		}
		ids = append(ids, item.ContentDetails.VideoID)
	}
	return ids, nil
}

type videoItem struct {
	ID      string `json:"id"`
	Snippet struct {
		Title                string    `json:"title"`
		Description          string    `json:"description"`
		PublishedAt          time.Time `json:"publishedAt"`
		ChannelID            string    `json:"channelId"`
		ChannelTitle         string    `json:"channelTitle"`
		LiveBroadcastContent string    `json:"liveBroadcastContent"`
	} `json:"snippet"`
	ContentDetails struct {
		Duration string `json:"duration"`
	} `json:"contentDetails"`
	Status struct {
		PrivacyStatus string `json:"privacyStatus"`
		Embeddable    bool   `json:"embeddable"`
		UploadStatus  string `json:"uploadStatus"`
	} `json:"status"`
	LiveStreamingDetails struct {
		ActualStartTime    time.Time `json:"actualStartTime"`
		ActualEndTime      time.Time `json:"actualEndTime"`
		ScheduledStartTime time.Time `json:"scheduledStartTime"`
		// YouTube writes this number as text.
		ConcurrentViewers string `json:"concurrentViewers"`
	} `json:"liveStreamingDetails"`
}

// Videos asks for any number of videos, 50 in a call. One that is missing in the
// result may not be shown: private, deleted or unknown.
func (r *Reader) Videos(ctx context.Context, ids []string) (map[string]Video, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		found   = make(map[string]Video, len(ids))
		failure error
		mu      sync.Mutex
		wait    sync.WaitGroup
		slots   = make(chan struct{}, parallelDetails)
	)
	for start := 0; start < len(ids); start += pageSize {
		batch := ids[start:min(start+pageSize, len(ids))]
		slots <- struct{}{}
		wait.Go(func() {
			defer func() { <-slots }()
			videos, err := r.videosPage(ctx, batch)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				// The first failure stops the others; theirs only say "cancelled".
				if failure == nil {
					failure = err
					cancel()
				}
				return
			}
			for _, video := range videos {
				found[video.ID] = video
			}
		})
	}
	wait.Wait()
	if failure != nil {
		return nil, failure
	}
	return found, nil
}

func (r *Reader) videosPage(ctx context.Context, ids []string) ([]Video, error) {
	var answer thing[videoItem]
	if err := r.get(ctx, "videos", url.Values{
		"part":       {"snippet,contentDetails,status,liveStreamingDetails"},
		"id":         {strings.Join(ids, ",")},
		"maxResults": {strconv.Itoa(pageSize)},
		"fields": {"items(id,snippet(title,description,publishedAt,channelId,channelTitle,liveBroadcastContent)," +
			"contentDetails(duration),status(privacyStatus,embeddable,uploadStatus)," +
			"liveStreamingDetails(actualStartTime,actualEndTime,scheduledStartTime,concurrentViewers))"},
	}, &answer); err != nil {
		return nil, err
	}
	videos := make([]Video, 0, len(answer.Items))
	for _, item := range answer.Items {
		if !ValidVideoID(item.ID) || !ValidChannelID(item.Snippet.ChannelID) {
			return nil, unreadable("videos")
		}
		video := Video{
			ID: item.ID, Title: clean(item.Snippet.Title), Description: clean(item.Snippet.Description),
			PublishedAt: item.Snippet.PublishedAt, ChannelID: item.Snippet.ChannelID,
			ChannelTitle: clean(item.Snippet.ChannelTitle),
			Privacy:      Privacy(item.Status.PrivacyStatus), Embeddable: item.Status.Embeddable,
			Processed: item.Status.UploadStatus == "processed", Broadcast: Broadcast(item.Snippet.LiveBroadcastContent),
			DurationSec: parseDuration(item.ContentDetails.Duration),
			ActualStart: item.LiveStreamingDetails.ActualStartTime, ActualEnd: item.LiveStreamingDetails.ActualEndTime,
			ScheduledStart: item.LiveStreamingDetails.ScheduledStartTime,
		}
		if viewers, err := strconv.Atoi(item.LiveStreamingDetails.ConcurrentViewers); err == nil && viewers >= 0 {
			video.Viewers = &viewers
		}
		videos = append(videos, video)
	}
	return videos, nil
}

func (r *Reader) ChannelByID(ctx context.Context, id string) (Channel, error) {
	return r.channel(ctx, "id", id)
}

// ChannelByHandle takes the name with or without its @.
func (r *Reader) ChannelByHandle(ctx context.Context, handle string) (Channel, error) {
	return r.channel(ctx, "forHandle", handle)
}

func (r *Reader) ChannelByUsername(ctx context.Context, name string) (Channel, error) {
	return r.channel(ctx, "forUsername", name)
}

func (r *Reader) channel(ctx context.Context, by, value string) (Channel, error) {
	type item struct {
		ID      string `json:"id"`
		Snippet struct {
			Title string `json:"title"`
		} `json:"snippet"`
		ContentDetails struct {
			RelatedPlaylists struct {
				Uploads string `json:"uploads"`
			} `json:"relatedPlaylists"`
		} `json:"contentDetails"`
	}
	var answer thing[item]
	if err := r.get(ctx, "channels", url.Values{
		"part":   {"snippet,contentDetails"},
		by:       {value},
		"fields": {"items(id,snippet(title),contentDetails(relatedPlaylists(uploads)))"},
	}, &answer); err != nil {
		return Channel{}, err
	}
	if len(answer.Items) == 0 {
		return Channel{}, &Error{Call: "channels", Outcome: NotFound, Status: http.StatusOK}
	}
	found := answer.Items[0]
	uploads := found.ContentDetails.RelatedPlaylists.Uploads
	if !ValidChannelID(found.ID) || !ValidPlaylistID(uploads) {
		return Channel{}, unreadable("channels")
	}
	return Channel{ID: found.ID, Title: clean(found.Snippet.Title), UploadsPlaylist: uploads}, nil
}

// get makes one call, and a second one after an error of the network or a 5xx.
func (r *Reader) get(ctx context.Context, call string, query url.Values, into any) error {
	if !r.client.Connected() {
		return &Error{Call: call, Outcome: KeyRefused}
	}
	var failure *Error
	for range 2 {
		if err := r.client.meter.Spend(ctx, r.use); err != nil {
			return err
		}
		failure = r.client.once(ctx, call, query, into)
		if failure == nil {
			return nil
		}
		if failure.Outcome == Quota {
			if err := r.client.meter.Exhausted(ctx); err != nil {
				return err
			}
		}
		if failure.Outcome != Unavailable || failure.Status == http.StatusOK || ctx.Err() != nil {
			break
		}
	}
	return failure
}

func (c *Client) once(ctx context.Context, call string, query url.Values, into any) *Error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/"+call+"?"+query.Encode(), nil)
	if err != nil {
		return &Error{Call: call, Outcome: Unavailable}
	}
	// In a header and not in the address: Go puts the address into its errors.
	request.Header.Set("X-Goog-Api-Key", c.key.Expose())
	response, err := c.http.Do(request)
	if err != nil {
		return &Error{Call: call, Outcome: Unavailable, cause: ctx.Err()}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes+1))
	if err != nil {
		return &Error{Call: call, Outcome: Unavailable, cause: ctx.Err()}
	}
	if response.StatusCode != http.StatusOK {
		return &Error{Call: call, Outcome: outcome(response.StatusCode, body), Status: response.StatusCode}
	}
	if len(body) > maxAnswerBytes || json.Unmarshal(body, into) != nil {
		return unreadable(call)
	}
	return nil
}

func unreadable(call string) *Error {
	return &Error{Call: call, Outcome: Unavailable, Status: http.StatusOK}
}

func outcome(status int, body []byte) Outcome {
	switch {
	case status == http.StatusNotFound:
		return NotFound
	case status == http.StatusTooManyRequests:
		return SlowDown
	case status >= 500 || status < 400:
		return Unavailable
	}
	var answer struct {
		Error struct {
			Errors  []struct{ Reason string }
			Details []struct{ Reason string }
		}
	}
	_ = json.Unmarshal(body, &answer)
	for _, reason := range append(answer.Error.Errors, answer.Error.Details...) {
		switch reason.Reason {
		case "quotaExceeded", "dailyLimitExceeded":
			return Quota
		case "rateLimitExceeded", "userRateLimitExceeded", "RATE_LIMIT_EXCEEDED":
			return SlowDown
		case "API_KEY_INVALID":
			return KeyRefused
		}
	}
	if status == http.StatusForbidden {
		return KeyRefused
	}
	return Refused
}

// clean drops what PostgreSQL cannot store as text.
func clean(text string) string { return strings.ReplaceAll(text, "\x00", "") }
