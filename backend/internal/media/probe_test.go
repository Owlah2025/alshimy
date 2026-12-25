package media

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// looked is an answer of ffprobe about invented streams.
func looked(streams ...map[string]any) filmLook {
	for index, stream := range streams {
		if _, ok := stream["index"]; !ok {
			stream["index"] = index
		}
	}
	text, _ := json.Marshal(map[string]any{"streams": streams})
	var look filmLook
	if err := json.Unmarshal(text, &look); err != nil {
		panic(err)
	}
	return look
}

func aPicture(width, height int, more ...any) map[string]any {
	return with(map[string]any{
		"codec_type": "video", "codec_name": "h264", "width": width, "height": height, "start_time": "0.000000", "duration": "600.000000",
	}, more...)
}

func aSound(kind string, more ...any) map[string]any {
	return with(map[string]any{
		"codec_type": "audio", "codec_name": kind, "channels": 2, "sample_rate": "48000", "start_time": "0.000000", "duration": "600.000000",
	}, more...)
}

func with(stream map[string]any, more ...any) map[string]any {
	for index := 0; index < len(more); index += 2 {
		stream[more[index].(string)] = more[index+1]
	}
	return stream
}

func upright(stream map[string]any, rotation float64) map[string]any {
	return with(stream, "side_data_list", []any{map[string]any{"rotation": rotation}})
}

var (
	cover     = map[string]any{"codec_type": "video", "codec_name": "png", "width": 600, "height": 600, "disposition": map[string]any{"attached_pic": 1}}
	subtitles = map[string]any{"codec_type": "subtitle", "codec_name": "mov_text", "start_time": "-3.000000"}
	chapters  = map[string]any{"codec_type": "data", "codec_name": "bin_data"}
	timecode  = map[string]any{"codec_type": "data"}
)

// Every line of "What ffprobe has to find".
func TestWhatAFilmMayBe(t *testing.T) {
	many := func(count int) []map[string]any {
		streams := []map[string]any{aPicture(1920, 1080)}
		for len(streams) < count {
			streams = append(streams, aSound("aac"))
		}
		return streams
	}
	for name, tc := range map[string]struct {
		streams []map[string]any
		want    failureCategory
	}{
		"nothing":                       {nil, failureVideoFormat},
		"32 streams":                    {many(32), ""},
		"33 streams":                    {many(33), failureVideoFormat},
		"sound only":                    {[]map[string]any{aSound("aac")}, failureVideoNoPicture},
		"sound with a cover picture":    {[]map[string]any{aSound("aac"), cover}, failureVideoNoPicture},
		"only a cover picture":          {[]map[string]any{cover}, failureVideoFormat},
		"only subtitles":                {[]map[string]any{subtitles}, failureVideoFormat},
		"H.265":                         {[]map[string]any{aPicture(1920, 1080, "codec_name", "hevc")}, ""},
		"MPEG-4":                        {[]map[string]any{aPicture(640, 480, "codec_name", "mpeg4")}, ""},
		"ProRes":                        {[]map[string]any{aPicture(1920, 1080, "codec_name", "prores"), aSound("pcm_s16le")}, ""},
		"AV1":                           {[]map[string]any{aPicture(1920, 1080, "codec_name", "av1"), aSound("aac")}, failureVideoFormat},
		"a picture without a size":      {[]map[string]any{aPicture(0, 0)}, failureVideoFormat},
		"4K":                            {[]map[string]any{aPicture(3840, 2160)}, ""},
		"4K of the cinema":              {[]map[string]any{aPicture(4096, 2160)}, ""},
		"4K upright":                    {[]map[string]any{upright(aPicture(3840, 2160), -90)}, ""},
		"4K stored upright":             {[]map[string]any{aPicture(2160, 3840)}, ""},
		"a square of 4096":              {[]map[string]any{aPicture(4096, 4096)}, failureVideoTooBig},
		"5K":                            {[]map[string]any{aPicture(5120, 2880)}, failureVideoTooBig},
		"20,000 x 20,000":               {[]map[string]any{aPicture(20000, 20000)}, failureVideoTooBig},
		"half a second":                 {[]map[string]any{aPicture(1920, 1080, "duration", "0.500000")}, failureVideoFormat},
		"no length":                     {[]map[string]any{with(aPicture(1920, 1080), "duration", nil)}, failureVideoFormat},
		"zero bytes of picture":         {[]map[string]any{aPicture(1920, 1080, "duration", "0.000000"), aSound("aac")}, failureVideoFormat},
		"four hours":                    {[]map[string]any{aPicture(1920, 1080, "duration", "14400.000000")}, ""},
		"five hours":                    {[]map[string]any{aPicture(1920, 1080, "duration", "18000.000000")}, failureVideoTooLong},
		"five hours of sound":           {[]map[string]any{aPicture(1920, 1080), aSound("aac", "duration", "18000.000000")}, failureVideoTooLong},
		"no sound":                      {[]map[string]any{aPicture(1920, 1080), chapters, timecode}, ""},
		"Opus":                          {[]map[string]any{aPicture(1920, 1080), aSound("opus")}, failureVideoSound},
		"FLAC":                          {[]map[string]any{aPicture(1920, 1080), aSound("flac")}, failureVideoSound},
		"mu-law":                        {[]map[string]any{aPicture(1920, 1080), aSound("pcm_mulaw")}, failureVideoSound},
		"a kind that nobody knows":      {[]map[string]any{aPicture(1920, 1080), with(aSound(""), "codec_name", nil)}, failureVideoSound},
		"sound without a channel":       {[]map[string]any{aPicture(1920, 1080), aSound("aac", "channels", 0)}, failureVideoSound},
		"sound without a rate":          {[]map[string]any{aPicture(1920, 1080), aSound("aac", "sample_rate", "0")}, failureVideoSound},
		"sound with nothing in it":      {[]map[string]any{aPicture(1920, 1080), aSound("aac", "duration", "0.000000")}, failureVideoSound},
		"subtitles, chapters and cover": {[]map[string]any{cover, subtitles, chapters, aPicture(1920, 1080), aSound("aac")}, ""},
	} {
		_, err := readFilm(looked(tc.streams...))
		var found *filmFault
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: refused with %v", name, err)
		case tc.want != "" && (!errors.As(err, &found) || found.category != tc.want):
			t.Errorf("%s: %v, want %s", name, err, tc.want)
		case tc.want != "" && processingFailureCategory(fmt.Errorf("looking: %w", err)) != tc.want:
			t.Errorf("%s: recorded as %s", name, processingFailureCategory(err))
		}
	}
}

func TestWhichStreamsAreTaken(t *testing.T) {
	for name, tc := range map[string]struct {
		look           filmLook
		picture, sound int
	}{
		"the usual":                          {looked(aPicture(1920, 1080), aSound("aac")), 0, 1},
		"an unreadable sound before":         {looked(aPicture(1920, 1080), aSound("opus"), aSound("aac")), 0, 2},
		"two sounds":                         {looked(aSound("ac3"), aPicture(1920, 1080), aSound("aac")), 1, 0},
		"a cover before the film":            {looked(cover, aPicture(1920, 1080)), 1, noSound},
		"a second picture of a foreign kind": {looked(aPicture(320, 240, "codec_name", "mjpeg"), aPicture(1920, 1080)), 1, noSound},
	} {
		found, err := readFilm(tc.look)
		if err != nil || found.picture != tc.picture || found.sound != tc.sound {
			t.Errorf("%s: picture %d and sound %d (%v), want %d and %d", name, found.picture, found.sound, err, tc.picture, tc.sound)
		}
	}
}

// Ends and not lengths, counted from the first start of any picture or sound.
func TestWhereAFilmEnds(t *testing.T) {
	for name, tc := range map[string]struct {
		look           filmLook
		picture, sound time.Duration
	}{
		"both from 0": {looked(aPicture(1920, 1080), aSound("aac")), 600 * time.Second, 600 * time.Second},
		"cut without encoding: the picture begins 7 seconds later": {
			looked(aPicture(1920, 1080, "start_time", "7.000000", "duration", "44.000000"), aSound("aac", "duration", "51.000000")),
			51 * time.Second, 51 * time.Second},
		"all begin at 5 seconds": {
			looked(aPicture(1920, 1080, "start_time", "5.000000"), aSound("aac", "start_time", "5.000000")),
			600 * time.Second, 600 * time.Second},
		"a left-out sound begins first": {
			looked(aPicture(1920, 1080, "start_time", "3.000000"), aSound("opus"), aSound("aac", "start_time", "2.000000")),
			603 * time.Second, 602 * time.Second},
		"subtitles before everything": {
			looked(subtitles, aPicture(1920, 1080), aSound("aac")), 600 * time.Second, 600 * time.Second},
		"without sound, and the picture begins late": {
			looked(aPicture(1920, 1080, "start_time", "7.000000")), 600 * time.Second, 0},
		"fragments without a start": {
			looked(with(aPicture(1920, 1080), "start_time", nil), with(aSound("aac"), "start_time", nil, "duration", "599.000000")),
			600 * time.Second, 599 * time.Second},
		"sound that goes on": {
			looked(aPicture(1920, 1080), aSound("aac", "duration", "604.000000")), 600 * time.Second, 604 * time.Second},
	} {
		found, err := readFilm(tc.look)
		if err != nil || found.pictureEnd != tc.picture || found.soundEnd != tc.sound {
			t.Errorf("%s: the picture ends at %s and the sound at %s (%v), want %s and %s", name, found.pictureEnd, found.soundEnd, err, tc.picture, tc.sound)
		}
	}
}

func TestTheSmallerOfTwoSecondsAndOnePercent(t *testing.T) {
	for _, tc := range []struct{ want, off time.Duration }{
		{3 * time.Second, 200 * time.Millisecond},
		{20 * time.Second, 200 * time.Millisecond},
		{100 * time.Second, time.Second},
		{200 * time.Second, 2 * time.Second},
		{4 * time.Hour, 2 * time.Second},
	} {
		for _, got := range []time.Duration{tc.want - tc.off, tc.want + tc.off} {
			if !sameLength(got, tc.want) {
				t.Errorf("%s does not count as %s", got, tc.want)
			}
		}
		for _, got := range []time.Duration{tc.want - tc.off - time.Millisecond, tc.want + tc.off + time.Millisecond, 0} {
			if sameLength(got, tc.want) {
				t.Errorf("%s counts as %s", got, tc.want)
			}
		}
	}
}

func TestWhichLevelsAFilmGets(t *testing.T) {
	for name, tc := range map[string]struct {
		stream map[string]any
		want   string
	}{
		"1080p":                  {aPicture(1920, 1080), "720p 480p"},
		"720p":                   {aPicture(1280, 720), "720p 480p"},
		"wide and low":           {aPicture(1280, 540), "720p 480p"},
		"600 lines":              {aPicture(1066, 600), "480p"},
		"360 lines":              {aPicture(640, 360), "480p"},
		"upright":                {upright(aPicture(1920, 1080), 90), "720p 480p"},
		"a small one, upright":   {upright(aPicture(640, 360), -90), "480p"},
		"turned over":            {upright(aPicture(1066, 600), 180), "480p"},
		"4K, stored lying down":  {upright(aPicture(3840, 2160), 90), "720p 480p"},
		"720 pixels wide and up": {upright(aPicture(720, 480), 90), "720p 480p"},
	} {
		found, err := readFilm(looked(tc.stream))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var names []string
		for _, level := range levelsOf(found) {
			names = append(names, level.Name)
		}
		if got := strings.Join(names, " "); got != tc.want {
			t.Errorf("%s gets %s, want %s", name, got, tc.want)
		}
	}
}

func TestTheKindOfHDR(t *testing.T) {
	for name, tc := range map[string]struct {
		stream map[string]any
		want   string
		fails  bool
	}{
		"standard":                 {map[string]any{"pix_fmt": "yuv420p", "color_transfer": "bt709", "color_primaries": "bt709"}, "", false},
		"says nothing":             {map[string]any{"pix_fmt": "yuv420p"}, "", false},
		"10 bits and says nothing": {map[string]any{"pix_fmt": "yuv420p10le", "color_transfer": "unknown", "color_primaries": "unknown"}, "", false},
		"an iPhone":                {map[string]any{"pix_fmt": "yuv420p10le", "color_transfer": "arib-std-b67", "color_primaries": "bt2020"}, "arib-std-b67", false},
		"HDR10":                    {map[string]any{"pix_fmt": "yuv420p10le", "color_transfer": "smpte2084", "color_primaries": "bt2020"}, "smpte2084", false},
		"HDR of no named kind":     {map[string]any{"pix_fmt": "yuv420p10le", "color_transfer": "unknown", "color_primaries": "bt2020"}, "arib-std-b67", false},
		"no kind of pixels":        {map[string]any{"pix_fmt": "unknown"}, "", true},
	} {
		var found film
		err := found.readColours(looked(tc.stream))
		if found.transfer != tc.want || (err != nil) != tc.fails {
			t.Errorf("%s: %q (%v), want %q", name, found.transfer, err, tc.want)
		}
	}
	var found film
	if err := found.readColours(looked()); err == nil {
		t.Error("a packet without a picture was read")
	}
}

func has(args []string, wanted ...string) bool {
	for at := range args {
		if at+len(wanted) <= len(args) && slices.Equal(args[at:at+len(wanted)], wanted) {
			return true
		}
	}
	return false
}

// Every line of "The run of ffmpeg".
func TestTheRunOfFFmpeg(t *testing.T) {
	hour := film{picture: 0, sound: 2, width: 1920, height: 1080, pictureEnd: time.Hour, soundEnd: time.Hour + 4*time.Second}
	args := filmArguments(hour, levelsOf(hour))
	// The picture and the sound each have a reader of their own, and both read
	// a file from outside.
	at := slices.Index(args, "-i")
	again := at + 2 + slices.Index(args[at+2:], "-i")
	before, after := args[:at], args[again:]
	if !slices.Equal(args[at+2:again], fromOutside()) || !has(args, "-i", "original") || !has(after, "-i", "original") {
		t.Errorf("the film is not read twice in the same careful way: %v", args[:again+2])
	}
	for _, wanted := range [][]string{
		{"-protocol_whitelist", "file"}, {"-f", "mov"}, {"-max_pixels", "8847360"}, {"-nostdin"}, {"-threads", "2"},
		{"-codec_whitelist", "h264,hevc,mpeg4,prores,aac,mp3float,ac3,eac3,alac,pcm_s16le,pcm_s16be,pcm_s24le,pcm_s24be,pcm_s32le,pcm_s32be,pcm_f32le,pcm_f32be"},
	} {
		if !has(before, wanted...) {
			t.Errorf("before the film stands no %v: %v", wanted, before)
		}
	}
	if got, want := outputsOf(after), []string{"720p/playlist.m3u8", "480p/playlist.m3u8", "sound.mp3"}; !slices.Equal(got, want) {
		t.Fatalf("the run writes %v, want %v", got, want)
	}
	outputs := splitOutputs(after)
	for index, level := range []struct{ maxrate, bufsize, piece string }{
		{"1200k", "2400k", "720p/s%05d.ts"}, {"500k", "1000k", "480p/s%05d.ts"},
	} {
		for _, wanted := range [][]string{
			{"-map", fmt.Sprintf("[picture%d]", index)}, {"-map", fmt.Sprintf("[sound%d]", index)},
			{"-c:v", "libx264"}, {"-profile:v", "main"}, {"-preset", "veryfast"}, {"-crf", "23"}, {"-threads", "2"},
			{"-maxrate", level.maxrate}, {"-bufsize", level.bufsize},
			{"-force_key_frames", "expr:gte(t,n_forced*2)"}, {"-sc_threshold", "0"}, {"-max_interleave_delta", "0"},
			{"-hls_time", "6"}, {"-hls_playlist_type", "vod"}, {"-hls_segment_filename", level.piece},
			{"-c:a", "aac"}, {"-b:a", "64k"},
		} {
			if !has(outputs[index], wanted...) {
				t.Errorf("output %d has no %v: %v", index, wanted, outputs[index])
			}
		}
	}
	for _, wanted := range [][]string{{"-map", "[sound2]"}, {"-c:a", "libmp3lame"}, {"-b:a", "64k"}, {"-f", "mp3"}} {
		if !has(outputs[2], wanted...) {
			t.Errorf("the MP3 has no %v: %v", wanted, outputs[2])
		}
	}
	for index, output := range outputs {
		// The later end, 3604 seconds, and 1%.
		for _, wanted := range [][]string{{"-t", "3640.040"}, {"-map_metadata", "-1"}, {"-map_chapters", "-1"}, {"-sn"}, {"-dn"}} {
			if !has(output, wanted...) {
				t.Errorf("output %d has no %v", index, wanted)
			}
		}
	}
	if slices.Contains(args, "-b:v") || slices.ContainsFunc(args, func(arg string) bool { return strings.HasPrefix(arg, "/") }) {
		t.Errorf("a bitrate beside -crf, or an address outside the scratch folder: %v", args)
	}

	const colours = "zscale=transferin=smpte2084:primariesin=bt2020:matrixin=bt2020nc:transfer=linear:npl=100,format=gbrpf32le," +
		"zscale=primaries=bt709,tonemap=tonemap=hable:desat=0,zscale=transfer=bt709:matrix=bt709:range=tv,"
	const thin = "fps=fps='if(gt(source_fps,0),clip(source_fps,10,30),30)',format=yuv420p"
	const large = "scale=w='min(iw,1280)':h='min(ih,720)':force_original_aspect_ratio=decrease:force_divisible_by=2,"
	const small = "scale=w='min(iw,854)':h='min(ih,480)':force_original_aspect_ratio=decrease:force_divisible_by=2"
	const sound = "aresample=async=1:first_pts=0,aresample=48000,aformat=channel_layouts=mono,"
	// Between the two ends the last picture stays, or the levels are silent.
	const stays = "fps=fps='if(gt(source_fps,0),clip(source_fps,10,30),30)':eof_action=pass,tpad=stop_mode=clone:stop_duration="
	for name, tc := range map[string]struct {
		film film
		want string
	}{
		"two levels and sound": {hour,
			"[0:0]" + large + stays + "4.000,format=yuv420p,split=2[picture0][large];[large]" + small + "[picture1] [1:2]" + sound + "asplit=3[sound0][sound1][sound2]"},
		"HDR without sound": {film{picture: 1, sound: noSound, width: 1080, height: 1920, transfer: "smpte2084"},
			"[0:1]" + large + colours + thin + ",split=2[picture0][large];[large]" + small + "[picture1]"},
		"the sound ends first": {film{picture: 0, sound: 1, width: 1280, height: 720, pictureEnd: time.Hour, soundEnd: time.Minute},
			"[0:0]" + large + thin + ",split=2[picture0][large];[large]" + small + "[picture1] [1:1]" + sound +
				"asplit=3[heard0][heard1][sound2];[heard0]apad=whole_dur=3600.000[sound0];[heard1]apad=whole_dur=3600.000[sound1]"},
		"a small one": {film{picture: 0, sound: 1, width: 640, height: 360},
			"[0:0]" + small + "," + thin + "[picture0] [1:1]" + sound + "asplit=2[sound0][sound1]"},
	} {
		var got []string
		args := filmArguments(tc.film, levelsOf(tc.film))
		for at, arg := range args {
			if arg == "-filter_complex" {
				got = append(got, args[at+1])
			}
		}
		if got := strings.Join(got, " "); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, tc.want)
		}
	}
	silent := film{sound: noSound, width: 640, height: 360, pictureEnd: time.Minute}
	args = filmArguments(silent, levelsOf(silent))
	if slices.Contains(args, "-c:a") || slices.Contains(args, "sound.mp3") || slices.Index(args, "-i") != lastIndex(args, "-i") || !slices.Equal(outputsOf(args[slices.Index(args, "-i"):]), []string{"480p/playlist.m3u8"}) {
		t.Errorf("a film without sound is asked for sound: %v", args)
	}
}

func lastIndex(args []string, wanted string) int {
	for at := len(args) - 1; at >= 0; at-- {
		if args[at] == wanted {
			return at
		}
	}
	return -1
}

func outputsOf(args []string) []string {
	var names []string
	for _, output := range splitOutputs(args) {
		names = append(names, output[len(output)-1])
	}
	return names
}

// splitOutputs cuts the arguments behind the filters into one list for each file.
func splitOutputs(args []string) [][]string {
	rest := args[lastIndex(args, "-filter_complex")+2:]
	var outputs [][]string
	for start, index := 0, 0; index < len(rest); index++ {
		if name := rest[index]; strings.HasSuffix(name, "/"+levelList) || name == soundFile {
			outputs = append(outputs, rest[start:index+1])
			start = index + 1
		}
	}
	return outputs
}

func TestTheTwoLooks(t *testing.T) {
	first := lookAtStreams("original")
	for _, wanted := range [][]string{{"-protocol_whitelist", "file"}, {"-f", "mov"}, {"-nofind_stream_info"}, {"-i", "original"}} {
		if !has(first, wanted...) {
			t.Errorf("the first look has no %v", wanted)
		}
	}
	if slices.Contains(first, "-codec_whitelist") {
		t.Error("the first look has a list of decoders and would give up on subtitles")
	}
	packet := copyOnePacket("original", 3, "packet.mov")
	for _, wanted := range [][]string{{"-codec_whitelist", filmDecoders}, {"-map", "0:3"}, {"-c", "copy"}, {"-frames:v", "1"}, {"-f", "mov", "packet.mov"}} {
		if !has(packet, wanted...) {
			t.Errorf("copying a packet has no %v", wanted)
		}
	}
	if !has(lookAtColours("packet.mov"), "-codec_whitelist", filmDecoders) {
		t.Error("the second look opens every decoder")
	}
}

func TestReadingTheListOfALevel(t *testing.T) {
	const head = "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:6\n"
	pieces, err := readLevelList(head + "#EXTINF:6.000000,\ns00000.ts\n#EXTINF:1.500000,\ns00001.ts\n#EXT-X-ENDLIST\n")
	if err != nil || !slices.Equal(pieces, []listedPiece{{"s00000.ts", 6 * time.Second}, {"s00001.ts", 1500 * time.Millisecond}}) {
		t.Fatalf("the list = %v, %v", pieces, err)
	}
	for name, list := range map[string]string{
		"not closed":            head + "#EXTINF:6.0,\ns00000.ts\n",
		"no piece":              head + "#EXT-X-ENDLIST\n",
		"a piece on a server":   head + "#EXTINF:6.0,\nhttps://evil.test/s.ts\n#EXT-X-ENDLIST\n",
		"a piece in the parent": head + "#EXTINF:6.0,\n../secret.ts\n#EXT-X-ENDLIST\n",
		"a piece in the root":   head + "#EXTINF:6.0,\n/etc/passwd\n#EXT-X-ENDLIST\n",
		"a hidden file":         head + "#EXTINF:6.0,\n.env\n#EXT-X-ENDLIST\n",
		"another protocol":      head + "#EXTINF:6.0,\nfile:s.ts\n#EXT-X-ENDLIST\n",
	} {
		if pieces, err := readLevelList(list); err == nil {
			t.Errorf("%s was taken: %v", name, pieces)
		}
	}
}

func TestTheListOfLevels(t *testing.T) {
	made := []madeLevel{
		{filmLevel: filmLevels[0], peak: 900000, average: 470000, width: 406, height: 720, codecs: "avc1.4d401e,mp4a.40.2", rate: "30.000"},
		{filmLevel: filmLevels[1], peak: 400000, average: 270000, width: 270, height: 480, codecs: "avc1.4d4015,mp4a.40.2"},
	}
	want := `#EXTM3U
#EXT-X-VERSION:3
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-STREAM-INF:BANDWIDTH=400000,AVERAGE-BANDWIDTH=270000,CODECS="avc1.4d4015,mp4a.40.2",RESOLUTION=270x480
480p/playlist.m3u8
#EXT-X-STREAM-INF:BANDWIDTH=900000,AVERAGE-BANDWIDTH=470000,CODECS="avc1.4d401e,mp4a.40.2",RESOLUTION=406x720,FRAME-RATE=30.000
720p/playlist.m3u8
`
	if got := master(made); got != want {
		t.Errorf("the list of levels is\n%s\nwant\n%s", got, want)
	}
	for text, want := range map[string]string{"30/1": "30.000", "30000/1001": "29.970", "0/0": "", "": ""} {
		if got := frameRate(text); got != want {
			t.Errorf("the rate of %q = %q, want %q", text, got, want)
		}
	}
	piece := filepath.Join(t.TempDir(), "piece.ts")
	if err := os.WriteFile(piece, []byte("G@\x11 PES \x00\x00\x00\x01\x09\xf0\x00\x00\x00\x01\x67\x4d\x40\x1f\xec"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := pictureCodec(piece); err != nil || got != "avc1.4d401f" {
		t.Errorf("the kind of the picture = %q, %v", got, err)
	}
	if err := os.WriteFile(piece, []byte("no picture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := pictureCodec(piece); err == nil {
		t.Errorf("a piece without a picture is %q", got)
	}
}
