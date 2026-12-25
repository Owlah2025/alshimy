package content

import (
	"strings"
	"unicode/utf8"
)

// SearchWords splits a text that arabic_normalize has written. A leading «ال» is
// dropped while three letters stay, so «صلاة» and «الصلاة» find the same.
// Normalised text is letters, digits and spaces, so no word can hold a character
// that LIKE reads as a pattern.
func SearchWords(normalized string) []string {
	words := strings.Fields(normalized)
	for i, word := range words {
		if rest, found := strings.CutPrefix(word, "ال"); found && utf8.RuneCountInString(rest) >= 3 {
			words[i] = rest
		}
	}
	return words
}
