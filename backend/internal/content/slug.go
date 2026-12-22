// Package content is the site's content: علوم (categories), standalone item
// types, series, lessons and standalone items, with the rules an admin edits
// them under (docs/product/BUSINESS_RULES.md, "Content").
package content

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// MaxSlugLength is counted in characters, not bytes: the database checks
// char_length, and an Arabic letter is two bytes.
const MaxSlugLength = 80

const tatweel = '\u0640'

// Slugify turns a title into the readable Arabic part of a page address
// (research R5): «شَرْحُ كتاب التوحيد» → «شرح-كتاب-التوحيد».
//
// It composes the text first (NFC), because أ typed as two code points (ا and
// a combining hamza) would otherwise lose its hamza with the diacritics.
// Diacritics and tatweel disappear, Arabic-Indic digits become Western ones,
// and every other run of characters that are not letters or digits becomes one
// hyphen. It returns "" when nothing is left.
func Slugify(title string) string {
	var out strings.Builder
	length := 0
	separate := false
	for _, r := range norm.NFC.String(title) {
		switch {
		case r == tatweel || unicode.Is(unicode.M, r) || unicode.Is(unicode.Cf, r):
			// Diacritics, tatweel and invisible direction marks sit inside words,
			// so they vanish without splitting the word.
			continue
		case unicode.IsLetter(r):
			r = unicode.ToLower(r)
		case unicode.IsDigit(r):
			r = westernDigit(r)
		default:
			separate = length > 0
			continue
		}
		if separate {
			if length+1 >= MaxSlugLength {
				break
			}
			out.WriteByte('-')
			length++
			separate = false
		}
		if length >= MaxSlugLength {
			break
		}
		out.WriteRune(r)
		length++
	}
	return out.String()
}

// UniqueSlug returns base, or base with the first free suffix -2, -3, … when
// taken reports a clash. The suffixed slug still fits MaxSlugLength.
func UniqueSlug(base string, taken func(string) bool) string {
	if !taken(base) {
		return base
	}
	for number := 2; ; number++ {
		suffix := "-" + strconv.Itoa(number)
		candidate := truncate(base, MaxSlugLength-len(suffix)) + suffix
		if !taken(candidate) {
			return candidate
		}
	}
}

func truncate(slug string, limit int) string {
	runes := []rune(slug)
	if len(runes) <= limit {
		return slug
	}
	return strings.TrimRight(string(runes[:limit]), "-")
}

// westernDigit maps ٣ (Arabic-Indic) and ۳ (Eastern Arabic-Indic) to 3. Other
// scripts' digits do not appear in the site's titles and are kept as typed.
func westernDigit(r rune) rune {
	switch {
	case r >= '\u0660' && r <= '\u0669':
		return '0' + (r - '\u0660')
	case r >= '\u06F0' && r <= '\u06F9':
		return '0' + (r - '\u06F0')
	default:
		return r
	}
}
