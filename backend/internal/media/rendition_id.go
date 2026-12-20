package media

import "errors"

// renditionID names one HLS rendition of a video. It is used inside object
// keys and playlist names, so only a short ASCII identifier is accepted.
type renditionID string

func parseRenditionID(value string) (renditionID, error) {
	if value == "" || len(value) > 64 {
		return "", errors.New("rendition identifier is malformed")
	}
	for index, character := range []byte(value) {
		if isASCIIAlphaNumeric(character) || (index > 0 && (character == '-' || character == '_')) {
			continue
		}
		return "", errors.New("rendition identifier is malformed")
	}
	return renditionID(value), nil
}

func isASCIIAlphaNumeric(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9'
}
