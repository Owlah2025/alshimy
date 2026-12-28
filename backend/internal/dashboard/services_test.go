package dashboard

import (
	"testing"
	"time"

	"github.com/Owlah2025/alshimy/backend/internal/live"
	"github.com/Owlah2025/alshimy/backend/internal/questions"
	"github.com/Owlah2025/alshimy/backend/internal/settings"
)

var noon = time.Date(2027, time.March, 10, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) time.Time { return noon.Add(-d) }

func pointer[T any](value T) *T { return &value }

func TestTheStateOfYouTube(t *testing.T) {
	connected := live.Detection{Connected: true, Channel: &settings.Channel{}, State: "not_live"}
	for name, test := range map[string]struct {
		detection live.Detection
		used      int
		want      State
		problem   string
	}{
		"quiet":                    {connected, 1820, OK, ""},
		"live":                     {live.Detection{Connected: true, Channel: &settings.Channel{}, State: "live"}, 0, OK, ""},
		"one below 80 percent":     {connected, 7999, OK, ""},
		"80 percent":               {connected, 8000, Warn, ""},
		"no key":                   {live.Detection{State: "unknown"}, 0, Off, ""},
		"no key, an old problem":   {live.Detection{State: "unknown", ChannelProblem: pointer("not_found")}, 0, Off, ""},
		"no channel yet":           {live.Detection{Connected: true, State: "unknown"}, 0, Off, ""},
		"a link without a channel": {live.Detection{Connected: true, State: "unknown", ChannelProblem: pointer("not_found")}, 0, Bad, "not_found"},
		"nobody looked lately":     {live.Detection{Connected: true, Channel: &settings.Channel{}, State: "unknown"}, 0, Warn, ""},
		"the key is refused":       {live.Detection{Connected: true, Channel: &settings.Channel{}, State: "unknown", Problem: pointer("key_refused")}, 0, Bad, "key_refused"},
	} {
		got := youTubeState(live.Status{Detection: test.detection, Usage: live.Usage{Units: test.used, Limit: 10000}})
		problem := ""
		if got.Problem != nil {
			problem = *got.Problem
		}
		if got.State != test.want || problem != test.problem || got.Used != test.used || got.Limit != 10000 {
			t.Errorf("%s: %+v (%s), want %s (%s)", name, got, problem, test.want, test.problem)
		}
	}
}

func TestTheStateOfTheEmails(t *testing.T) {
	for name, test := range map[string]struct {
		on            bool
		sent, waiting int
		limit         int64
		row           *check
		want          State
		full          bool
	}{
		"switched off":            {false, 0, 0, 100, nil, Off, false},
		"none today":              {true, 0, 0, 100, nil, OK, false},
		"one below 80 percent":    {true, 79, 0, 100, nil, OK, false},
		"80 percent":              {true, 80, 0, 100, nil, Warn, false},
		"answers wait for a day":  {true, 80, 3, 100, nil, Warn, true},
		"the last one":            {true, 100, 0, 100, nil, Warn, true},
		"the provider says so":    {true, 41, 0, 100, &check{pausedUntil: pointer(noon.Add(time.Minute))}, Warn, true},
		"the pause is over":       {true, 0, 0, 100, &check{pausedUntil: pointer(noon)}, OK, false},
		"no limit":                {true, 5000, 0, 0, nil, OK, false},
		"no limit, but a refusal": {true, 5000, 0, 0, &check{pausedUntil: pointer(noon.Add(time.Hour))}, Warn, true},
	} {
		got := emailState(test.on, questions.EmailsOfADay{Sent: test.sent, Waiting: test.waiting}, test.limit, test.row, noon)
		if got.State != test.want || got.Full != test.full || got.Sent != test.sent || got.Waiting != test.waiting || got.Limit != test.limit {
			t.Errorf("%s: %+v, want %s, full %v", name, got, test.want, test.full)
		}
	}
}

func TestTheStateOfTheBot(t *testing.T) {
	began := ago(3 * time.Hour)
	for name, test := range map[string]struct {
		row   *check
		want  State
		since *time.Time
	}{
		"no bot":                       {nil, Off, nil},
		"works":                        {&check{ok: true, at: ago(time.Minute), waiting: 2}, OK, nil},
		"looked at two hours ago":      {&check{ok: true, at: ago(2 * time.Hour)}, OK, nil},
		"nobody looked for longer":     {&check{ok: true, at: ago(2*time.Hour + time.Second)}, Warn, nil},
		"silent":                       {&check{at: ago(time.Minute), since: &began}, Bad, &began},
		"silent, from an older worker": {&check{at: ago(time.Minute)}, Bad, pointer(ago(time.Minute))},
	} {
		got := telegramState(test.row, noon)
		if got.State != test.want || (got.Since == nil) != (test.since == nil) || got.Since != nil && !got.Since.Equal(*test.since) {
			t.Errorf("%s: %+v, want %s since %v", name, got, test.want, test.since)
		}
	}
}

func TestTheStateOfTheStorage(t *testing.T) {
	for name, test := range map[string]struct {
		row     *check
		want    State
		bytes   int64
		dollars float64
	}{
		"never counted":     {nil, Off, 0, 0},
		"a full site":       {&check{ok: true, at: ago(time.Hour), publicBytes: 80e9, privateBytes: 6e9}, OK, 86e9, 1.14},
		"two days old":      {&check{ok: true, at: ago(48 * time.Hour), publicBytes: 1e9}, OK, 1e9, 0},
		"older than that":   {&check{ok: true, at: ago(48*time.Hour + time.Second), publicBytes: 20e9}, Warn, 20e9, 0.15},
		"the free part":     {&check{ok: true, at: noon, publicBytes: 10e9}, OK, 10e9, 0},
		"a little above it": {&check{ok: true, at: noon, publicBytes: 11e9}, OK, 11e9, 0.02},
	} {
		// The price of 2026, which gives the numbers of the plan.
		got := storageState(test.row, noon)
		if test.row != nil {
			got.Dollars = dollarsAMonth(got.Bytes, time.Date(2026, time.December, 31, 23, 59, 0, 0, time.UTC))
		}
		if got.State != test.want || got.Bytes != test.bytes || got.Dollars != test.dollars {
			t.Errorf("%s: %+v, want %s, %d bytes, %v dollars", name, got, test.want, test.bytes, test.dollars)
		}
	}
	if of := dollarsAMonth(110e9, time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)); of != 1.85 {
		t.Errorf("100 GB above the free part cost %v dollars from 2027 on, want 1.85", of)
	}
}

func TestTheStateOfTheBackup(t *testing.T) {
	for name, test := range map[string]struct {
		row  *check
		want State
	}{
		"none yet":        {nil, Off},
		"last night":      {&check{ok: true, at: ago(9 * time.Hour)}, OK},
		"26 hours":        {&check{ok: true, at: ago(26 * time.Hour)}, OK},
		"older than that": {&check{ok: true, at: ago(26*time.Hour + time.Second)}, Bad},
	} {
		got := backupState(test.row, noon)
		if got.State != test.want || (got.At == nil) != (test.row == nil) {
			t.Errorf("%s: %+v, want %s", name, got, test.want)
		}
	}
}

func TestTheStateOfTheFilms(t *testing.T) {
	for name, test := range map[string]struct {
		failed, preparing, waiting int
		want                       State
	}{
		"none":          {0, 0, 0, OK},
		"at work":       {0, 1, 2, OK},
		"a failed film": {1, 1, 0, Bad},
	} {
		got := videoState(filmCounts{failed: test.failed, preparing: test.preparing, waiting: test.waiting})
		if got.State != test.want || got.Failed != test.failed || got.Preparing != test.preparing || got.Waiting != test.waiting {
			t.Errorf("%s: %+v, want %s", name, got, test.want)
		}
	}
}
