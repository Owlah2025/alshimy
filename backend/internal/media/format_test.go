package media

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPDFValidationUsesActualBytes(t *testing.T) {
	if !contentMatchesDeclaredType([]byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"), "application/pdf") {
		t.Fatal("a real PDF header was rejected")
	}
	for name, body := range map[string][]byte{
		"empty":          {},
		"html":           []byte("<!doctype html><html><body>not a pdf</body></html>"),
		"zip archive":    []byte("PK\x03\x04\x14\x00\x00\x00\x08\x00"),
		"late signature": append(bytes.Repeat([]byte{'x'}, 2048), []byte("%PDF-1.7")...),
	} {
		t.Run(name, func(t *testing.T) {
			if contentMatchesDeclaredType(body, "application/pdf") {
				t.Fatal("non-PDF bytes were accepted as a PDF")
			}
		})
	}
}

// realFFmpegWebMPrefix is the first 48 bytes of a WebM file produced by
// ffmpeg (`ffmpeg -f lavfi -i testsrc -c:v libvpx out.webm`). Byte-for-byte it
// is the canonical EBML header: the EBML ID, a one-byte header size (0x9f),
// then EBMLVersion/EBMLReadVersion/EBMLMaxIDLength/EBMLMaxSizeLength, the
// DocType element `42 82 84 "webm"` -- size 0x84 because "webm" is four bytes
// long -- then DocTypeVersion/DocTypeReadVersion and the start of the Segment.
// libvpx (VP8) and libvpx-vp9 emit an identical header here.
var realFFmpegWebMPrefix = []byte{
	0x1a, 0x45, 0xdf, 0xa3, 0x9f, 0x42, 0x86, 0x81, 0x01, 0x42, 0xf7, 0x81,
	0x01, 0x42, 0xf2, 0x81, 0x04, 0x42, 0xf3, 0x81, 0x08, 0x42, 0x82, 0x84,
	0x77, 0x65, 0x62, 0x6d, 0x42, 0x87, 0x81, 0x02, 0x42, 0x85, 0x81, 0x02,
	0x18, 0x53, 0x80, 0x67, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x07, 0xe1,
}

// realFFmpegMatroskaPrefix is the same probe against `-f matroska` output. It
// differs only in the DocType element: `42 82 88 "matroska"`.
var realFFmpegMatroskaPrefix = []byte{
	0x1a, 0x45, 0xdf, 0xa3, 0xa3, 0x42, 0x86, 0x81, 0x01, 0x42, 0xf7, 0x81,
	0x01, 0x42, 0xf2, 0x81, 0x04, 0x42, 0xf3, 0x81, 0x08, 0x42, 0x82, 0x88,
	0x6d, 0x61, 0x74, 0x72, 0x6f, 0x73, 0x6b, 0x61, 0x42, 0x87, 0x81, 0x04,
	0x42, 0x85, 0x81, 0x02, 0x18, 0x53, 0x80, 0x67, 0x01, 0x00, 0x00, 0x00,
}

// TestWebMDetectionMatchesRealEncoderOutput pins the detector to the DocType
// encoding real encoders emit. The previous implementation searched for the
// literal bytes `42 82 85 "webm"`, which no canonical four-byte DocType ever
// contains, so every genuine ffmpeg WebM fell through to generic validation.
func TestWebMDetectionMatchesRealEncoderOutput(t *testing.T) {
	if !hasWebMFileTypeHeader(realFFmpegWebMPrefix) {
		t.Fatal("real ffmpeg WebM output was not detected as WebM")
	}
	if got := recognizedVideoContentType(realFFmpegWebMPrefix); got != "video/webm" {
		t.Fatalf("real ffmpeg WebM output was recognized as %q, want video/webm", got)
	}
	if !contentTypeMismatch(realFFmpegWebMPrefix, "video/mp4") {
		t.Fatal("real ffmpeg WebM declared as MP4 was not a typed content-type mismatch")
	}
	if contentTypeMismatch(realFFmpegWebMPrefix, "video/webm") {
		t.Fatal("real ffmpeg WebM declared as WebM was classified as a mismatch")
	}
}

func TestSupportedVideoContainersUseStoredBytesAsAuthority(t *testing.T) {
	mp4 := []byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 0, 1}
	mov := []byte{0, 0, 0, 20, 'f', 't', 'y', 'p', 'q', 't', ' ', ' ', 0, 0, 0, 0, 'q', 't', ' ', ' '}
	if !contentMatchesDeclaredType(mp4, "video/mp4") {
		t.Fatal("stored MP4 bytes did not satisfy the MP4 declaration")
	}
	if !contentMatchesDeclaredType(mov, "video/quicktime") {
		t.Fatal("stored QuickTime bytes did not satisfy the QuickTime declaration")
	}
	if contentMatchesDeclaredType(realFFmpegWebMPrefix, "video/mp4") {
		t.Fatal("stored WebM bytes satisfied an MP4 declaration")
	}
}

// TestWebMDetectionStaysConservative keeps the widened detection from turning
// neighbouring or unknown byte sequences into WebM content-type mismatches.
func TestWebMDetectionStaysConservative(t *testing.T) {
	// A bare EBML header carrying every sibling element except DocType.
	bareEBML := []byte{
		0x1a, 0x45, 0xdf, 0xa3, 0x94, 0x42, 0x86, 0x81, 0x01, 0x42, 0xf7, 0x81,
		0x01, 0x42, 0xf2, 0x81, 0x04, 0x42, 0xf3, 0x81, 0x08, 0x42, 0x87, 0x81,
		0x02, 0x42, 0x85, 0x81, 0x02,
	}
	// The DocType element bytes present, but not inside a parsable EBML header.
	docTypeInJunk := append([]byte{0x1a, 0x45, 0xdf, 0xa3, 0xff, 0xff, 0xff, 0xff},
		append([]byte{0x42, 0x82, 0x84}, []byte("webm")...)...)

	for name, body := range map[string][]byte{
		"bare EBML without DocType": bareEBML,
		"real ffmpeg Matroska":      realFFmpegMatroskaPrefix,
		"DocType bytes in junk":     docTypeInJunk,
		"arbitrary bytes":           {0x00, 0xff, 0x01, 0x7f, 0x80, 0xfe, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa},
		"truncated EBML magic":      {0x1a, 0x45, 0xdf},
		"MP4":                       append([]byte{0x00, 0x00, 0x00, 0x20, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d}, bytes.Repeat([]byte{0x00}, 8)...),
		"PDF":                       []byte("%PDF-1.7\n"),
	} {
		t.Run(name, func(t *testing.T) {
			if hasWebMFileTypeHeader(body) {
				t.Fatal("non-WebM bytes were detected as WebM")
			}
			if contentTypeMismatch(body, "video/quicktime") && recognizedVideoContentType(body) == "video/webm" {
				t.Fatal("non-WebM bytes produced a typed WebM content-type mismatch")
			}
		})
	}
}

func TestBytesThatAreNoFilmAreATypedMismatchForFilmsOnly(t *testing.T) {
	webm := realFFmpegWebMPrefix
	if !contentTypeMismatch(webm, "video/mp4") {
		t.Fatal("recognized WebM bytes were not classified as an MP4 content-type mismatch")
	}
	if contentTypeMismatch(webm, "video/webm") {
		t.Fatal("matching WebM content was classified as a mismatch")
	}
	// Spec 005: whatever is not a film by its first bytes is one reason for a
	// film, "not a video", also when nobody knows what the bytes are.
	if !contentTypeMismatch([]byte{0x00, 0xff, 0x01, 0x7f, 0x80, 0xfe}, "video/mp4") {
		t.Fatal("unknown bytes sent as a film were not classified as a content-type mismatch")
	}
	if !contentTypeMismatch([]byte("%PDF-1.7\n"), "video/mp4") {
		t.Fatal("a PDF sent as a film was not classified as a content-type mismatch")
	}
	if contentTypeMismatch([]byte{0x00, 0xff, 0x01, 0x7f, 0x80, 0xfe}, "audio/mpeg") {
		t.Fatal("the reasons of the other kinds changed")
	}
	if contentTypeMismatch(webm, "application/pdf") {
		t.Fatal("video bytes for a non-video declaration were overclassified")
	}
}

// fileTypeBox is the first box of an MP4, MOV or HEIC file with this brand.
func fileTypeBox(brand string) []byte {
	return append([]byte{0, 0, 0, 20, 'f', 't', 'y', 'p'}, []byte(brand+"\x00\x00\x00\x00"+brand)...)
}

// notFilms are files that somebody names .mp4 or .mov.
func notFilms(t *testing.T) map[string][]byte {
	t.Helper()
	return map[string][]byte{
		"HEIC picture":             fileTypeBox("heic"),
		"HEIF picture":             fileTypeBox("mif1"),
		"M4A sound":                fileTypeBox("M4A "),
		"AVI":                      []byte("RIFF\x24\x00\x00\x00AVI LIST\x00\x00\x00\x00hdrl"),
		"MKV":                      realFFmpegMatroskaPrefix,
		"WebM":                     realFFmpegWebMPrefix,
		"PNG picture":              readTestdata(t, "cover.png"),
		"HTML page":                []byte("<!doctype html><html><body>not a film</body></html>"),
		"empty":                    {},
		"box that ends too early":  {0, 0, 0, 20, 'f', 't', 'y', 'p'},
		"box with a wrong length":  append([]byte{0, 0, 0, 8, 'f', 't', 'y', 'p'}, []byte("qt  \x00\x00\x00\x00")...),
		"brand somewhere later on": append(bytes.Repeat([]byte{0}, 32), fileTypeBox("qt  ")...),
	}
}

// FR-037: the bytes decide. An MP4 that is called MOV is as good as the other
// way round, because one reader opens both.
func TestAFilmIsAnMP4OrMOVByItsFirstBytes(t *testing.T) {
	films := map[string][]byte{
		"MOV of an iPhone": fileTypeBox("qt  "),
		"M4V":              fileTypeBox("M4V "),
	}
	for _, brand := range []string{"isom", "iso2", "iso4", "iso5", "iso6", "avc1", "mp41", "mp42", "dash"} {
		films["MP4 "+brand] = fileTypeBox(brand)
	}
	for _, declared := range []string{"video/mp4", "video/quicktime", "Video/QuickTime "} {
		for name, body := range films {
			if !contentMatchesDeclaredType(body, declared) || contentTypeMismatch(body, declared) {
				t.Errorf("%s declared as %s was refused", name, declared)
			}
		}
		for name, body := range notFilms(t) {
			if contentMatchesDeclaredType(body, declared) || !contentTypeMismatch(body, declared) {
				t.Errorf("%s declared as %s was taken for a film", name, declared)
			}
		}
	}
	for name, body := range films {
		if contentMatchesDeclaredType(body, "audio/mpeg") || contentMatchesDeclaredType(body, "image/png") {
			t.Errorf("%s was taken for another kind", name)
		}
	}
}

func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// FR-011: MP3 is checked by content. The real fixtures pass; a WAV renamed
// .mp3, an MP4, a PDF and text are refused, whatever the declared type says.
func TestMP3ValidationUsesActualBytes(t *testing.T) {
	for _, name := range []string{"silent-3s.mp3", "silent-60s.mp3"} {
		if !contentMatchesDeclaredType(readTestdata(t, name)[:maxTypeProbeBytes], "audio/mpeg") {
			t.Fatalf("the fixture %s was refused as MP3", name)
		}
	}
	tagged := append([]byte{'I', 'D', '3', 4, 0, 0, 0, 0, 0, 20}, make([]byte, 20)...)
	tagged = append(tagged, readTestdata(t, "silent-3s.mp3")[:64]...)
	if !contentMatchesDeclaredType(tagged, "audio/mpeg") {
		t.Fatal("an MP3 with an ID3v2 tag was refused")
	}
	mp4 := append([]byte{0, 0, 0, 0x18}, []byte("ftypisom\x00\x00\x02\x00isomiso2")...)
	for name, body := range map[string][]byte{
		"empty":            {},
		"wav renamed .mp3": readTestdata(t, "not-audio.mp3"),
		"mp4":              mp4,
		"pdf":              readTestdata(t, "one-page.pdf"),
		"text":             []byte("ID3 is not enough on its own"),
		"bad sync":         {0xFF, 0x00, 0x90, 0x00},
		"reserved version": {0xFF, 0xEB, 0x90, 0x00},
		"layer II":         {0xFF, 0xFD, 0x90, 0x00},
		"bad bitrate":      {0xFF, 0xFB, 0xF0, 0x00},
		"empty ID3 tag":    {'I', 'D', '3', 4, 0, 0, 0, 0, 0, 0, 'x', 'y', 'z', 'w'},
	} {
		t.Run(name, func(t *testing.T) {
			if contentMatchesDeclaredType(body, "audio/mpeg") {
				t.Fatal("non-MP3 bytes were accepted as MP3")
			}
		})
	}
}

// FR-013: a cover is JPEG, PNG or WebP by content.
func TestImageValidationUsesActualBytes(t *testing.T) {
	if !contentMatchesDeclaredType(readTestdata(t, "cover.png"), "image/png") {
		t.Fatal("the PNG fixture was refused")
	}
	if !contentMatchesDeclaredType(readTestdata(t, "thumbnail.webp"), "image/webp") {
		t.Fatal("the WebP fixture was refused")
	}
	if contentMatchesDeclaredType(readTestdata(t, "cover.png"), "image/jpeg") {
		t.Fatal("a PNG was accepted as a JPEG")
	}
	if contentMatchesDeclaredType(readTestdata(t, "one-page.pdf"), "image/png") {
		t.Fatal("a PDF was accepted as a PNG")
	}
}

func TestPDFFixtureIsAPDF(t *testing.T) {
	if !contentMatchesDeclaredType(readTestdata(t, "one-page.pdf"), "application/pdf") {
		t.Fatal("the PDF fixture was refused")
	}
	if contentMatchesDeclaredType(readTestdata(t, "silent-3s.mp3"), "application/pdf") {
		t.Fatal("an MP3 was accepted as a PDF")
	}
}

// An ID3 tag longer than the probe is reported, so the check can read past it
// instead of refusing an MP3 that carries cover art.
func TestID3TagLength(t *testing.T) {
	header := []byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0x40, 0x00} // 0x40<<7 = 8192
	if length, ok := id3TagLength(header); !ok || length != 10+8192 {
		t.Fatalf("id3TagLength = %d, %v", length, ok)
	}
	if hasMP3Header(append(header, make([]byte, 100)...)) {
		t.Fatal("a prefix that ends inside the tag was accepted")
	}
	for _, bad := range [][]byte{
		[]byte("ID3 is not a tag"),
		{'I', 'D', '3', 9, 0, 0, 0, 0, 0, 1},
		{'I', 'D', '3', 3, 0, 0, 0x80, 0, 0, 1},
	} {
		if _, ok := id3TagLength(bad); ok {
			t.Fatalf("%q read as an ID3 tag", bad)
		}
	}
}
