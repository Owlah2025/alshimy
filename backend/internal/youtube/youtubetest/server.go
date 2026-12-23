// Package youtubetest is a YouTube in memory, for tests only (spec 004,
// research R3). It answers the four calls that internal/youtube makes, with the
// shapes the documentation gives, and it is changed through commands: from Go
// with Do, from a browser test with POST /_control.
package youtubetest

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RefusedKey is the one key that the fake calls invalid.
const RefusedKey = "refused"

type Video struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Channel      string    `json:"channel"`
	Privacy      string    `json:"privacy"`
	Embeddable   bool      `json:"embeddable"`
	UploadStatus string    `json:"upload_status"`
	DurationSec  int       `json:"duration_sec"`
	PublishedAt  time.Time `json:"published_at"`

	deleted   bool
	broadcast string
	started   time.Time
	ended     time.Time
	scheduled time.Time
	viewers   *int
}

type playlist struct {
	id, title, channel string
	private            bool
	videos             []string
}

type channel struct {
	id, title, handle, username string
}

// Call is one question the fake got. It never holds the key.
type Call struct {
	Path  string     `json:"path"`
	Query url.Values `json:"query"`
}

type failure struct {
	as    string
	calls int
}

type Server struct {
	mu        sync.Mutex
	now       func() time.Time
	delay     time.Duration
	channels  []*channel
	playlists map[string]*playlist
	videos    map[string]*Video
	calls     []Call
	units     int
	fail      *failure
}

// New gives an empty YouTube with one channel, ChannelID.
func New() *Server {
	server := &Server{now: time.Now}
	server.clear()
	return server
}

func (s *Server) clear() {
	s.channels = []*channel{{id: ChannelID, title: ChannelTitle, handle: ChannelHandle, username: ChannelUsername}}
	s.playlists, s.videos = map[string]*playlist{}, map[string]*Video{}
	s.calls, s.units, s.fail, s.delay = nil, 0, nil, 0
}

// SetClock moves the time that the fake writes on new videos and streams.
func (s *Server) SetClock(now func() time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = now
}

// SetDelay makes every answer take this long.
func (s *Server) SetDelay(delay time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.delay = delay
}

// Units is how many calls were counted, Calls what they asked.
func (s *Server) Units() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.units
}

func (s *Server) Calls() []Call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.Trim(r.URL.Path, "/")
	if path == "_control" {
		s.control(w, r)
		return
	}
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "httpMethodNotAllowed", "")
		return
	}
	key := r.Header.Get("X-Goog-Api-Key")
	if key == "" {
		writeError(w, http.StatusForbidden, "forbidden", "")
		return
	}
	if key == RefusedKey {
		writeError(w, http.StatusBadRequest, "badRequest", "API_KEY_INVALID")
		return
	}

	query := r.URL.Query()
	s.mu.Lock()
	s.units++
	s.calls = append(s.calls, Call{Path: path, Query: query})
	as, delay := s.nextFailure(query), s.delay
	s.mu.Unlock()

	if delay > 0 {
		wait(r, delay)
	}
	switch as {
	case "quota":
		writeError(w, http.StatusForbidden, "quotaExceeded", "")
		return
	case "rate":
		writeError(w, http.StatusForbidden, "rateLimitExceeded", "RATE_LIMIT_EXCEEDED")
		return
	case "500":
		writeError(w, http.StatusInternalServerError, "backendError", "")
		return
	case "timeout":
		wait(r, 30*time.Second)
		return
	case "empty":
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	switch path {
	case "playlists":
		s.answer(w, query, s.playlistAnswer(query), "")
	case "playlistItems":
		s.playlistItems(w, query)
	case "videos":
		s.answer(w, query, s.videoAnswer(query), "")
	case "channels":
		s.answer(w, query, s.channelAnswer(query), "")
	default:
		writeError(w, http.StatusNotFound, "notFound", "")
	}
}

func wait(r *http.Request, delay time.Duration) {
	select {
	case <-r.Context().Done():
	case <-time.After(delay):
	}
}

// nextFailure is called with the lock held. "half" lets a first page through.
func (s *Server) nextFailure(query url.Values) string {
	if s.fail == nil {
		return ""
	}
	if s.fail.as == "half" {
		if query.Get("pageToken") == "" {
			return ""
		}
		return "500"
	}
	as := s.fail.as
	if s.fail.calls > 0 {
		s.fail.calls--
		if s.fail.calls == 0 {
			s.fail = nil
		}
	}
	return as
}

func (s *Server) channelTitle(id string) string {
	for _, c := range s.channels {
		if c.id == id {
			return c.title
		}
	}
	return ""
}

func (s *Server) playlistAnswer(query url.Values) []map[string]any {
	items := []map[string]any{}
	for _, id := range strings.Split(query.Get("id"), ",") {
		list := s.playlists[id]
		if list == nil || list.private {
			continue
		}
		items = append(items, map[string]any{
			"kind": "youtube#playlist", "id": list.id,
			"snippet": map[string]any{
				"title": list.title, "description": "",
				"channelId": list.channel, "channelTitle": s.channelTitle(list.channel),
			},
			"contentDetails": map[string]any{"itemCount": len(list.videos)},
		})
	}
	return items
}

// uploads is what a channel shows in its own list: public videos and streams,
// the newest first.
func (s *Server) uploads(channelID string) []string {
	var videos []*Video
	for _, video := range s.videos {
		if video.Channel == channelID && !video.deleted && video.Privacy == "public" {
			videos = append(videos, video)
		}
	}
	slices.SortFunc(videos, func(a, b *Video) int {
		if order := b.PublishedAt.Compare(a.PublishedAt); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	ids := make([]string, len(videos))
	for index, video := range videos {
		ids[index] = video.ID
	}
	return ids
}

func (s *Server) playlistItems(w http.ResponseWriter, query url.Values) {
	id := query.Get("playlistId")
	var ids []string
	if channelID, isUploads := strings.CutPrefix(id, "UU"); isUploads && s.channelTitle("UC"+channelID) != "" {
		ids = s.uploads("UC" + channelID)
	} else if list := s.playlists[id]; list != nil && !list.private {
		ids = list.videos
	} else {
		writeError(w, http.StatusNotFound, "playlistNotFound", "")
		return
	}

	size, _ := strconv.Atoi(query.Get("maxResults"))
	if size <= 0 {
		size = 5
	}
	size = min(size, 50)
	start := 0
	if token := query.Get("pageToken"); token != "" {
		position, ok := strings.CutPrefix(token, "PAGE")
		parsed, err := strconv.Atoi(position)
		if !ok || err != nil || parsed > len(ids) {
			writeError(w, http.StatusBadRequest, "invalidPageToken", "")
			return
		}
		start = parsed
	}
	end := min(start+size, len(ids))
	items := []map[string]any{}
	for position := start; position < end; position++ {
		items = append(items, s.entry(ids[position], position))
	}
	next := ""
	if end < len(ids) {
		next = "PAGE" + strconv.Itoa(end)
	}
	s.answer(w, query, items, next)
}

func (s *Server) entry(id string, position int) map[string]any {
	video := s.videos[id]
	details := map[string]any{"videoId": id}
	snippet := map[string]any{"position": position, "resourceId": map[string]any{"kind": "youtube#video", "videoId": id}}
	status := map[string]any{}
	switch {
	case video == nil || video.deleted:
		snippet["title"], status["privacyStatus"] = "Deleted video", "privacyStatusUnspecified"
	case video.Privacy == "private":
		snippet["title"], status["privacyStatus"] = "Private video", "private"
	default:
		snippet["title"], status["privacyStatus"] = video.Title, video.Privacy
		details["videoPublishedAt"] = video.PublishedAt.UTC().Format(time.RFC3339)
	}
	return map[string]any{"kind": "youtube#playlistItem", "snippet": snippet, "contentDetails": details, "status": status}
}

func (s *Server) videoAnswer(query url.Values) []map[string]any {
	items := []map[string]any{}
	for _, id := range strings.Split(query.Get("id"), ",") {
		video := s.videos[id]
		if video == nil || video.deleted || video.Privacy == "private" {
			continue
		}
		item := map[string]any{
			"kind": "youtube#video", "id": id,
			"snippet": map[string]any{
				"title": video.Title, "description": video.Description,
				"publishedAt": video.PublishedAt.UTC().Format(time.RFC3339),
				"channelId":   video.Channel, "channelTitle": s.channelTitle(video.Channel),
				"liveBroadcastContent": video.broadcast,
			},
			"contentDetails": map[string]any{"duration": isoDuration(video.DurationSec)},
			"status": map[string]any{
				"privacyStatus": video.Privacy, "embeddable": video.Embeddable, "uploadStatus": video.UploadStatus,
			},
		}
		live := map[string]any{}
		for name, at := range map[string]time.Time{
			"actualStartTime": video.started, "actualEndTime": video.ended, "scheduledStartTime": video.scheduled,
		} {
			if !at.IsZero() {
				live[name] = at.UTC().Format(time.RFC3339)
			}
		}
		if video.broadcast == "live" && video.viewers != nil {
			live["concurrentViewers"] = strconv.Itoa(*video.viewers)
		}
		if len(live) > 0 {
			item["liveStreamingDetails"] = live
		}
		items = append(items, item)
	}
	return items
}

func (s *Server) channelAnswer(query url.Values) []map[string]any {
	items := []map[string]any{}
	for _, c := range s.channels {
		handle := strings.TrimPrefix(query.Get("forHandle"), "@")
		if c.id != query.Get("id") && (handle == "" || c.handle != handle) &&
			(query.Get("forUsername") == "" || c.username != query.Get("forUsername")) {
			continue
		}
		items = append(items, map[string]any{
			"kind": "youtube#channel", "id": c.id,
			"snippet":        map[string]any{"title": c.title},
			"contentDetails": map[string]any{"relatedPlaylists": map[string]any{"likes": "", "uploads": "UU" + strings.TrimPrefix(c.id, "UC")}},
		})
	}
	return items
}

// answer keeps only what "part" and "fields" ask for, as YouTube does, so a
// field that the client forgot to name is missing in the tests as well.
func (s *Server) answer(w http.ResponseWriter, query url.Values, items []map[string]any, next string) {
	parts := strings.Split(query.Get("part"), ",")
	for _, item := range items {
		for name := range item {
			if name != "id" && name != "kind" && !slices.Contains(parts, name) {
				delete(item, name)
			}
		}
	}
	answer := map[string]any{"kind": "youtube#listResponse", "items": items}
	if next != "" {
		answer["nextPageToken"] = next
	}
	fields := query.Get("fields")
	if fields == "" {
		writeJSON(w, http.StatusOK, answer)
		return
	}
	// Through JSON once, so that the filter sees plain maps and lists.
	var plain any
	encoded, _ := json.Marshal(answer)
	_ = json.Unmarshal(encoded, &plain)
	writeJSON(w, http.StatusOK, keep(plain, parseFields(fields)))
}

type fieldTree map[string]fieldTree

// parseFields reads a mask such as "a,b(c,d(e))".
func parseFields(mask string) fieldTree {
	root := fieldTree{}
	stack, name := []fieldTree{root}, ""
	add := func() fieldTree {
		if name == "" {
			return nil
		}
		child := fieldTree{}
		stack[len(stack)-1][name] = child
		name = ""
		return child
	}
	for _, letter := range mask {
		switch letter {
		case ',':
			add()
		case '(':
			stack = append(stack, add())
		case ')':
			add()
			stack = stack[:len(stack)-1]
		default:
			name += string(letter)
		}
	}
	add()
	return root
}

func keep(value any, fields fieldTree) any {
	if len(fields) == 0 {
		return value
	}
	switch typed := value.(type) {
	case []any:
		for index := range typed {
			typed[index] = keep(typed[index], fields)
		}
	case map[string]any:
		for name, child := range typed {
			if wanted, ok := fields[name]; ok {
				typed[name] = keep(child, wanted)
			} else {
				delete(typed, name)
			}
		}
	}
	return value
}

func isoDuration(seconds int) string {
	if seconds <= 0 {
		return "P0D"
	}
	text := "P"
	if days := seconds / 86400; days > 0 {
		text += strconv.Itoa(days) + "D"
	}
	seconds %= 86400
	if seconds > 0 {
		text += "T"
		for _, unit := range []struct {
			size int
			name string
		}{{3600, "H"}, {60, "M"}, {1, "S"}} {
			if count := seconds / unit.size; count > 0 {
				text += strconv.Itoa(count) + unit.name
			}
			seconds %= unit.size
		}
	}
	return text
}

func writeError(w http.ResponseWriter, status int, reason, detail string) {
	body := map[string]any{
		"code": status, "message": "test answer",
		"errors": []any{map[string]any{"message": "test answer", "domain": "youtube", "reason": reason}},
	}
	if detail != "" {
		body["details"] = []any{map[string]any{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "reason": detail}}
	}
	writeJSON(w, status, map[string]any{"error": body})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
