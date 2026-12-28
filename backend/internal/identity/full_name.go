package identity

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// NameError says what is wrong with a full name, without the name.
type NameError string

const (
	NameTooFewWords NameError = "TOO_FEW_WORDS"
	NameLettersOnly NameError = "LETTERS_ONLY"
	NameTooShort    NameError = "TOO_SHORT"
	NameTooLong     NameError = "TOO_LONG"
)

func (e NameError) Error() string { return "the full name is refused: " + string(e) }

const (
	fullNameWords    = 3
	fullNameMinRunes = 6
	fullNameMaxRunes = 60
)

// FullName is the name as it will stand on a certificate (BR-A2): three words of
// Arabic letters. Double spaces and the invisible marks that come along with a
// pasted text are taken out. Nothing else is changed: vowel signs and stretched
// letters are refused, because leaving them out would change what is printed.
func FullName(typed string) (string, error) {
	words := strings.Fields(strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, typed))
	name := strings.Join(words, " ")
	for _, r := range name {
		if r != ' ' && !arabicLetter(r) {
			return "", NameLettersOnly
		}
	}
	switch runes := utf8.RuneCountInString(name); {
	case len(words) < fullNameWords:
		return "", NameTooFewWords
	case runes < fullNameMinRunes:
		return "", NameTooShort
	case runes > fullNameMaxRunes:
		return "", NameTooLong
	}
	return name, nil
}

// arabicLetter is a letter on its own. The range has چ and ڤ of Egyptian names,
// and leaves out the stretch, vowel signs, digits and whole words in one sign.
func arabicLetter(r rune) bool {
	return r >= 0x0620 && r <= 0x06D3 && r != 0x0640 && unicode.IsLetter(r)
}
