package media

import (
	"errors"
	"testing"
)

func probeOf(duration string, streams ...[2]string) processorProbe {
	var probe processorProbe
	probe.Format.Duration = duration
	for _, s := range streams {
		probe.Streams = append(probe.Streams, struct {
			CodecType string `json:"codec_type"`
			CodecName string `json:"codec_name"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		}{CodecType: s[0], CodecName: s[1]})
	}
	return probe
}

// T009: the duration comes from one MP3 audio stream and is rounded to the
// nearest second; anything else is AUDIO_UNREADABLE.
func TestAudioDurationSeconds(t *testing.T) {
	if got, err := audioDurationSeconds(probeOf("3.056327", [2]string{"audio", "mp3"})); err != nil || got != 3 {
		t.Fatalf("duration = %d, %v", got, err)
	}
	if got, err := audioDurationSeconds(probeOf("14399.6", [2]string{"audio", "mp3"})); err != nil || got != 14400 {
		t.Fatalf("a four-hour recording = %d, %v", got, err)
	}
	for name, probe := range map[string]processorProbe{
		"no stream":      probeOf("3.0"),
		"pcm audio":      probeOf("3.0", [2]string{"audio", "pcm_s16le"}),
		"two streams":    probeOf("3.0", [2]string{"audio", "mp3"}, [2]string{"audio", "mp3"}),
		"zero duration":  probeOf("0", [2]string{"audio", "mp3"}),
		"no duration":    probeOf("N/A", [2]string{"audio", "mp3"}),
		"over a day":     probeOf("90000", [2]string{"audio", "mp3"}),
		"a video stream": probeOf("3.0", [2]string{"audio", "mp3"}, [2]string{"video", "h264"}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := audioDurationSeconds(probe); !errors.Is(err, ErrAudioUnreadable) || !errors.Is(err, ErrInvalidMedia) {
				t.Fatalf("err = %v, want ErrAudioUnreadable", err)
			}
		})
	}
}
