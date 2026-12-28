package questions

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// What a wording can hold that says who asked (FR-032).
const (
	FoundName  = "name"
	FoundEmail = "email"
	FoundPhone = "phone"
	FoundLink  = "link"
)

// Finding is a place in what everybody will read that may say who asked. Text is
// as it stands there, so that the page can show it and take it out.
type Finding struct {
	Where string `json:"where"`
	Kind  string `json:"kind"`
	Text  string `json:"text"`
}

// PersonalDetailsError has the findings that the admin has not seen yet. Its text
// says none of them, because errors end up in logs.
type PersonalDetailsError struct{ Findings []Finding }

func (*PersonalDetailsError) Error() string { return "questions: the wording may say who asked" }

// leastNameLetters: a shorter word of a name is in too many other words.
const leastNameLetters = 3

const (
	digit = `[0-9٠-٩۰-۹]`
	// apart is what no address holds.
	apart = `\s\p{Z}<>()\[\]،,;؛"«»`
)

// personal are the forms of what is found without knowing the asker. An address of
// an email holds one of a site, so the first that finds a place has it.
var personal = []struct {
	kind string
	form *regexp.Regexp
}{
	{FoundEmail, regexp.MustCompile(`[^@＠:` + apart + `]+[@＠][^@＠:` + apart + `]+\.[^@＠:` + apart + `]*[\p{L}\p{N}]`)},
	{FoundLink, regexp.MustCompile(`(?i)https?://[^` + apart + `]+|(?:[a-z0-9-]+\.)+[a-z]{2,}(?:[/:?#][^` + apart + `]*)?|[@＠][a-z0-9_.]*[a-z0-9_]{3}`)},
	{FoundPhone, regexp.MustCompile(`[+＋]?` + digit + `(?:[\p{Zs}\-‐-―.()\[\]]*` + digit + `){7,}`)},
}

var writtenWord = regexp.MustCompile(`[\p{L}\p{M}\p{N}]+`)

// place is from one byte of a text up to another.
type place struct {
	kind     string
	from, to int
}

func (p place) meets(from, to int) bool { return from < p.to && p.from < to }

// findPersonal looks through what everybody will read for the asker's name and for
// addresses, numbers and links. It finds too much rather than too little: an
// admin reads each place and decides (contracts/http-api.md).
func findPersonal(ctx context.Context, db queryer, name string, texts []Finding) ([]Finding, error) {
	names, err := namesOf(ctx, db, name)
	if err != nil {
		return nil, err
	}
	var found []Finding
	for _, text := range texts {
		places := []place{}
		for _, one := range personal {
			for _, at := range one.form.FindAllStringIndex(text.Text, -1) {
				// The end of a sentence is no part of a link.
				at[1] = at[0] + len(strings.TrimRight(text.Text[at[0]:at[1]], ".!?:؟"))
				if !slices.ContainsFunc(places, func(p place) bool { return p.meets(at[0], at[1]) }) {
					places = append(places, place{one.kind, at[0], at[1]})
				}
			}
		}
		named, err := namedIn(ctx, db, names, text.Text, places)
		if err != nil {
			return nil, err
		}
		places = append(places, named...)
		slices.SortFunc(places, func(a, b place) int { return a.from - b.from })
		for _, p := range places {
			one := Finding{Where: text.Where, Kind: p.kind, Text: text.Text[p.from:p.to]}
			if !slices.Contains(found, one) {
				found = append(found, one)
			}
		}
	}
	return found, nil
}

// asSearched is each word as the search has it, so that أحمد, احمد and أَحْمَد are one.
func asSearched(ctx context.Context, db queryer, words []string) ([]string, error) {
	var normalized []string
	if err := db.QueryRow(ctx, `
		SELECT ARRAY(SELECT arabic_normalize(word) FROM unnest($1::text[]) WITH ORDINALITY AS w (word, place) ORDER BY place)`, words).Scan(&normalized); err != nil {
		return nil, failed("reading words", err)
	}
	return normalized, nil
}

// nameWords are the words of a name in one spelling. Written says which of them
// stand there, and the others are two that follow each other without the space:
// «عبد الله» and «عبدالله» are one name.
type nameWords struct{ written, joined map[string]bool }

func namesOf(ctx context.Context, db queryer, name string) (nameWords, error) {
	names := nameWords{written: map[string]bool{}, joined: map[string]bool{}}
	words, err := asSearched(ctx, db, writtenWord.FindAllString(name, -1))
	if err != nil {
		return names, err
	}
	keep := func(kept map[string]bool, word string) {
		if utf8.RuneCountInString(word) >= leastNameLetters && !strings.Contains(word, " ") {
			kept[word] = true
		}
	}
	for i, word := range words {
		keep(names.written, word)
		if i > 0 && words[i-1] != "" && word != "" {
			keep(names.joined, words[i-1]+word)
		}
	}
	return names, nil
}

// namedIn are the words of a text that hold a word of the name.
func namedIn(ctx context.Context, db queryer, names nameWords, text string, taken []place) ([]place, error) {
	if len(names.written)+len(names.joined) == 0 {
		return nil, nil
	}
	var free [][]int
	var words []string
	for _, at := range writtenWord.FindAllStringIndex(text, -1) {
		if !slices.ContainsFunc(taken, func(p place) bool { return p.meets(at[0], at[1]) }) {
			free, words = append(free, at), append(words, text[at[0]:at[1]])
		}
	}
	words, err := asSearched(ctx, db, words)
	if err != nil {
		return nil, err
	}
	var found []place
	for i, word := range words {
		switch {
		case saysName(word, names.written), saysName(word, names.joined):
			found = append(found, place{FoundName, free[i][0], free[i][1]})
		case i > 0 && strings.TrimSpace(text[free[i-1][1]:free[i][0]]) == "" && saysName(words[i-1]+word, names.written):
			found = append(found, place{FoundName, free[i-1][0], free[i][1]})
		}
	}
	return found, nil
}

// saysName finds a word of a name in a word of a text, also behind one or two of
// the letters و ف ب ل ك («لأحمد», «ولأحمد»), and behind a ل that took the ا of the
// article: «السيد» becomes «للسيد», and «الله» «لله».
func saysName(word string, names map[string]bool) bool {
	for range 1 + 2 {
		if names[word] {
			return true
		}
		if rest, found := strings.CutPrefix(word, "لل"); found && (names["ال"+rest] || names["الل"+rest]) {
			return true
		}
		first, size := utf8.DecodeRuneInString(word)
		if !strings.ContainsRune("وفبلك", first) {
			return false
		}
		word = word[size:]
	}
	return false
}
