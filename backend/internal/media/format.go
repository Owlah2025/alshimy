package media

import (
	"bytes"
	"encoding/binary"
	"strings"

	"github.com/gabriel-vasile/mimetype"
)

// contentMatchesDeclaredType is the bounded prefix probe run against the first
// bytes of the stored object.
func contentMatchesDeclaredType(prefix []byte, declared string) bool {
	if len(prefix) == 0 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(declared)) {
	case "video/mp4", "video/quicktime":
		return isFilm(prefix)
	case "application/pdf":
		return hasPDFHeader(prefix)
	case "audio/mpeg":
		return hasMP3Header(prefix)
	// The library calls a recording from a browser a film, because both have the
	// same first bytes. That one holds no film is found out by the preparing
	// (voice.go).
	case "audio/webm":
		return hasWebMFileTypeHeader(prefix)
	case "audio/mp4":
		return hasMP4FileTypeBox(prefix) || hasAppleSoundBox(prefix)
	default:
		return strings.EqualFold(mimetype.Detect(prefix).String(), strings.TrimSpace(declared))
	}
}

// contentTypeMismatch tells a file that is no film by its first bytes from the
// other refusals. It is one reason, "not a video", whether or not the bytes are
// known. The other kinds keep the generic refusal.
func contentTypeMismatch(prefix []byte, declared string) bool {
	switch strings.ToLower(strings.TrimSpace(declared)) {
	case "video/mp4", "video/quicktime":
		return !isFilm(prefix)
	default:
		return false
	}
}

// isFilm accepts what the preparing opens with its one reader: MP4, and the MOV
// and M4V of Apple. Which of them was declared does not matter, only the bytes
// do (spec 005, FR-037).
func isFilm(prefix []byte) bool {
	return hasMP4FileTypeBox(prefix) || hasAppleFileTypeBox(prefix)
}

func recognizedVideoContentType(prefix []byte) string {
	switch {
	case hasMP4FileTypeBox(prefix):
		return "video/mp4"
	case hasAppleFileTypeBox(prefix):
		return "video/quicktime"
	case hasWebMFileTypeHeader(prefix):
		return "video/webm"
	default:
		return ""
	}
}

// ebmlMagic is the EBML master element ID that opens every Matroska-family
// container, WebM included. On its own it proves nothing about the DocType.
var ebmlMagic = []byte{0x1a, 0x45, 0xdf, 0xa3}

// ebmlDocTypeID is the two-byte EBML element ID of DocType.
var ebmlDocTypeID = []byte{0x42, 0x82}

// hasWebMFileTypeHeader recognizes WebM by walking the bounded EBML header and
// reading the DocType element, rather than matching one hardcoded length
// encoding. Real encoder output writes DocType as 0x42 0x82 0x84 "webm" (a
// four-byte string), so a detector pinned to a single size byte silently
// misses genuine files. The walk stays deliberately narrow: the object must
// open with the EBML ID, the header must parse element by element, and the
// DocType value must be exactly "webm". A bare EBML header without a DocType,
// a Matroska DocType, and unknown or corrupt bytes are all left unclassified
// so they continue through generic validation instead of becoming typed
// content-type mismatches.
func hasWebMFileTypeHeader(prefix []byte) bool {
	if len(prefix) < 16 || !bytes.HasPrefix(prefix, ebmlMagic) {
		return false
	}
	body, ok := ebmlHeaderBody(prefix)
	if !ok {
		return false
	}
	docType, ok := ebmlHeaderDocType(body)
	if !ok {
		return false
	}
	return docType == "webm"
}

// ebmlHeaderBody returns the bytes of the EBML header master element. It fails
// closed when the declared header size is unknown, absent, or not fully
// present in the bounded prefix.
func ebmlHeaderBody(prefix []byte) ([]byte, bool) {
	rest := prefix[len(ebmlMagic):]
	size, width, ok := readEBMLDataSize(rest)
	if !ok {
		return nil, false
	}
	rest = rest[width:]
	if size == 0 || size > uint64(len(rest)) {
		return nil, false
	}
	return rest[:size], true
}

// ebmlHeaderDocType walks the EBML header's children and returns the DocType
// string. Every element is length-prefixed, so an element that does not parse
// or does not fit ends the walk without a result.
func ebmlHeaderDocType(body []byte) (string, bool) {
	for len(body) > 0 {
		idWidth, ok := ebmlVIntWidth(body[0])
		if !ok || idWidth > len(body) {
			return "", false
		}
		id := body[:idWidth]
		rest := body[idWidth:]

		size, sizeWidth, ok := readEBMLDataSize(rest)
		if !ok {
			return "", false
		}
		rest = rest[sizeWidth:]
		if size > uint64(len(rest)) {
			return "", false
		}
		value := rest[:size]

		if bytes.Equal(id, ebmlDocTypeID) {
			// EBML strings may be zero-padded to a fixed width.
			return string(bytes.TrimRight(value, "\x00")), true
		}
		body = rest[size:]
	}
	return "", false
}

// readEBMLDataSize reads a variable-length integer used as an element size.
// Unknown-length elements (all value bits set) are rejected: the header must
// state its own bounds for the walk above to stay bounded.
func readEBMLDataSize(b []byte) (uint64, int, bool) {
	if len(b) == 0 {
		return 0, 0, false
	}
	width, ok := ebmlVIntWidth(b[0])
	if !ok || width > len(b) {
		return 0, 0, false
	}
	value := uint64(b[0]) & (uint64(0xff) >> uint(width))
	unknown := value == uint64(0xff)>>uint(width)
	for _, c := range b[1:width] {
		value = value<<8 | uint64(c)
		if c != 0xff {
			unknown = false
		}
	}
	if unknown {
		return 0, 0, false
	}
	return value, width, true
}

// ebmlVIntWidth derives a variable-length integer's byte count from the
// position of its leading marker bit.
func ebmlVIntWidth(first byte) (int, bool) {
	for width := 1; width <= 8; width++ {
		if first&(0x80>>uint(width-1)) != 0 {
			return width, true
		}
	}
	return 0, false
}

// hasMP4FileTypeBox accepts only a bounded ISO-BMFF file-type signature for
// video/mp4. A client declaration, extension, or generic octet-stream probe
// is not evidence that arbitrary bytes are an MP4 file.
func hasMP4FileTypeBox(prefix []byte) bool {
	switch fileTypeBrand(prefix) {
	case "isom", "iso2", "iso4", "iso5", "iso6", "avc1", "mp41", "mp42", "dash":
		return true
	default:
		return false
	}
}

// hasAppleFileTypeBox accepts the two brands an iPhone, a Mac and iTunes write.
func hasAppleFileTypeBox(prefix []byte) bool {
	brand := fileTypeBrand(prefix)
	return brand == "qt  " || brand == "M4V "
}

// hasAppleSoundBox accepts the brands of the voice memos and of iTunes.
func hasAppleSoundBox(prefix []byte) bool {
	brand := fileTypeBrand(prefix)
	return brand == "M4A " || brand == "M4B "
}

// fileTypeBrand is the brand in the file-type box that opens an MP4 or MOV, or
// "" for anything else.
func fileTypeBrand(prefix []byte) string {
	if len(prefix) < 16 || binary.BigEndian.Uint32(prefix[:4]) < 16 || string(prefix[4:8]) != "ftyp" {
		return ""
	}
	return string(prefix[8:12])
}

// hasPDFHeader requires the PDF signature at the very start of the object,
// tolerating only leading whitespace. Bytes that merely contain "%PDF-"
// somewhere are not a PDF.
func hasPDFHeader(prefix []byte) bool {
	trimmed := bytes.TrimLeft(prefix, " \t\r\n\v\f")
	return bytes.HasPrefix(trimmed, []byte("%PDF-"))
}

// hasMP3Header recognises an MP3 file from its first bytes: an ID3v2 tag
// followed by an MPEG audio frame, or an MPEG audio frame at the very start.
// The frame header must name layer III with a valid bitrate and sample rate,
// so a WAV, an MP4 or a text file renamed to .mp3 is refused by its content
// (spec 002 edge case: "refused after its content is checked, not only its
// name"). Whether the whole file decodes is proved later by ffprobe.
//
// The prefix must reach past the ID3 tag; id3TagLength tells the caller how
// much to read when a tag (with cover art, say) is longer than the usual probe.
func hasMP3Header(prefix []byte) bool {
	frame := prefix
	if tag, ok := id3TagLength(prefix); ok {
		if tag >= len(prefix) {
			return false
		}
		frame = prefix[tag:]
		// Some encoders pad between the tag and the first frame.
		for len(frame) > 0 && frame[0] == 0 {
			frame = frame[1:]
		}
	}
	return isMP3FrameHeader(frame)
}

// id3TagLength reports the byte length of a leading ID3v2 tag, header and
// footer included, or false when the bytes do not open with a valid one.
func id3TagLength(prefix []byte) (int, bool) {
	if len(prefix) < 10 || string(prefix[:3]) != "ID3" {
		return 0, false
	}
	if prefix[3] < 2 || prefix[3] > 4 || prefix[4] == 0xFF {
		return 0, false
	}
	// The size is four 7-bit bytes (syncsafe), excluding the 10-byte header.
	if prefix[6]|prefix[7]|prefix[8]|prefix[9] >= 0x80 {
		return 0, false
	}
	size := int(prefix[6])<<21 | int(prefix[7])<<14 | int(prefix[8])<<7 | int(prefix[9])
	length := 10 + size
	if prefix[5]&0x10 != 0 {
		length += 10 // footer present
	}
	return length, true
}

func isMP3FrameHeader(b []byte) bool {
	if len(b) < 4 || b[0] != 0xFF || b[1]&0xE0 != 0xE0 {
		return false
	}
	version := (b[1] >> 3) & 0x03    // 01 is reserved
	layer := (b[1] >> 1) & 0x03      // 01 is layer III
	bitrate := (b[2] >> 4) & 0x0F    // 0000 free, 1111 bad
	sampleRate := (b[2] >> 2) & 0x03 // 11 reserved
	return version != 0x01 && layer == 0x01 && bitrate != 0x00 && bitrate != 0x0F && sampleRate != 0x03
}
