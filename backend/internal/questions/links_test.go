package questions

import (
	"encoding/hex"
	"fmt"
	"net/netip"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/identity"
)

const testKey = "0a1b2c3d4e5f60718293a4b5c6d7e8f90a1b2c3d4e5f60718293a4b5c6d7e8f9"

func testLinks(t *testing.T, key string) *Links {
	t.Helper()
	links, err := NewLinks(config.NewSecret(key))
	if err != nil {
		t.Fatal(err)
	}
	return links
}

// Values that were computed with another program. A link that somebody has goes on
// working only as long as nothing here changes, so a new value is a decision.
func TestDerivationsStayAsTheyAre(t *testing.T) {
	links := testLinks(t, testKey)
	question := uuid.MustParse("9e000000-0000-0000-0000-000000000001")
	for name, test := range map[string]struct{ got, want string }{
		"track":   {links.Track(question), "FkQnRWZR1pmT_gln2hjMcDwgYApdIpJe7dZZXArtin4"},
		"start":   {links.Start(question), "n3hq0M_1MSqzwlybrWEm9vaVWeeourCv"},
		"digest":  {hex.EncodeToString(Digest(links.Track(question))), "2c905104c4181ce1bb1156b1f8fac69b2de3a000fb71070b198829064ba2f592"},
		"email":   {hex.EncodeToString(links.EmailCount("asker@example.com")), "f2ee50bfebb8779b36c2e14f03a2f67a853d419890bc735dec1699612bab435c"},
		"network": {hex.EncodeToString(links.NetworkCount(netip.MustParseAddr("192.0.2.7"))), "ac210cf0205eaea1837b50ff737b185cb6a96caaef444950bd74bb4481e2419e"},
		"IPv6":    {hex.EncodeToString(links.NetworkCount(netip.MustParseAddr("2001:db8:1:2:3:4:5:6"))), "8e41665a5f7b7afcf3578ef20ed82ea425ba7a468030fd17a4424a7085559b7e"},
	} {
		if test.got != test.want {
			t.Errorf("%s = %s, want %s", name, test.got, test.want)
		}
	}
}

func TestLinksOfAQuestion(t *testing.T) {
	links, others := testLinks(t, testKey), testLinks(t, strings.Repeat("ab", 32))
	seen := map[string]bool{}
	for range 200 {
		question := uuid.New()
		track, start := links.Track(question), links.Start(question)
		if len(track) != 43 || len(start) != 32 || !ValidTrack(track) || !ValidStart(start) {
			t.Fatalf("links of %d and %d letters", len(track), len(start))
		}
		// Telegram sees start, and nobody may get from it to the page.
		if strings.HasPrefix(track, start) || track[:8] == start[:8] || strings.Contains(track, start[8:16]) {
			t.Fatal("start and track have something in common")
		}
		for _, link := range []string{track, start, others.Track(question), others.Start(question)} {
			if seen[link] {
				t.Fatal("two links are the same")
			}
			seen[link] = true
		}
		if links.Track(question) != track {
			t.Fatal("a second link is another one")
		}
	}
}

func TestWhatCanBeALink(t *testing.T) {
	good := strings.Repeat("aZ09-_x", 7)[:43]
	for token, want := range map[string]bool{
		good: true, good[1:]: false, good + "a": false, "": false, good[1:] + "=": false, good[1:] + "/": false,
		good[1:] + " ": false, good[2:] + "ا": false, good[1:] + "\x00": false,
	} {
		if ValidTrack(token) != want {
			t.Errorf("ValidTrack(%q) = %t", token, !want)
		}
	}
	if !ValidStart(good[:32]) || ValidStart(good) || ValidStart(good[:31]+".") {
		t.Error("ValidStart takes another form")
	}
}

// FR-002: the spellings of one mailbox are counted together, and two mailboxes
// never are.
func TestCountedAddresses(t *testing.T) {
	links := testLinks(t, testKey)
	count := func(typed string) string {
		t.Helper()
		normalized, err := identity.NormalizeEmail(typed)
		if err != nil {
			t.Fatalf("%q: %v", typed, err)
		}
		return hex.EncodeToString(links.EmailCount(normalized))
	}
	for _, same := range [][]string{
		{"asker@example.com", " Asker@Example.COM ", "asker+1@example.com", "asker+a+b@example.com", "‏asker@example.com‏"},
		{"some.one@gmail.com", "someone@gmail.com", "s.o.m.e.o.n.e@googlemail.com", "SomeOne+sheikh@GoogleMail.com"},
	} {
		for _, typed := range same[1:] {
			if count(typed) != count(same[0]) {
				t.Errorf("%q and %q are counted apart", typed, same[0])
			}
		}
	}
	different := []string{
		"asker@example.com", "asker@example.org", "asker2@example.com", "as.ker@example.com", "asker-1@example.com",
		"asker@gmail.com", "asker@mail.example.com", "asker@gmail.com.example.com",
	}
	for i, one := range different {
		for _, other := range different[i+1:] {
			if count(one) == count(other) {
				t.Errorf("%q and %q are counted together", one, other)
			}
		}
	}
}

func TestCountedNetworks(t *testing.T) {
	links := testLinks(t, testKey)
	count := func(address string) string {
		return hex.EncodeToString(links.NetworkCount(netip.MustParseAddr(address)))
	}
	for one, other := range map[string]string{
		"192.0.2.7":                     "::ffff:192.0.2.7",
		"2001:db8:1:2::1":               "2001:db8:1:2:ffff:ffff:ffff:ffff",
		"fe80:0:0:0:1:2:3:4%interface0": "fe80::1",
	} {
		if count(one) != count(other) {
			t.Errorf("%s and %s are counted apart", one, other)
		}
	}
	for one, other := range map[string]string{"192.0.2.7": "192.0.2.8", "2001:db8:1:2::1": "2001:db8:1:3::1"} {
		if count(one) == count(other) {
			t.Errorf("%s and %s are counted together", one, other)
		}
	}
	// An address and a network that look alike have nothing to do with each other.
	if hex.EncodeToString(links.EmailCount("192.0.2.7")) == count("192.0.2.7") {
		t.Error("an address and a network have the same key")
	}
}

func TestCodes(t *testing.T) {
	form := regexp.MustCompile(`^Q-[23456789ABCDEFGHJKMNPQRSTVWXYZ]{5}$`)
	letters, codes := map[rune]bool{}, map[string]bool{}
	for range 2000 {
		code, err := newCode()
		if err != nil {
			t.Fatal(err)
		}
		if !form.MatchString(code) {
			t.Fatalf("code = %q", code)
		}
		codes[code] = true
		for _, letter := range code[2:] {
			letters[letter] = true
		}
	}
	if len(letters) != len(codeAlphabet) || len(codes) < 1990 {
		t.Errorf("%d letters in %d different codes", len(letters), len(codes))
	}
}

func TestTheKeyStaysInside(t *testing.T) {
	for _, bad := range []string{"", testKey[2:], testKey + "00", strings.Repeat("z", 64)} {
		_, err := NewLinks(config.NewSecret(bad))
		if err == nil {
			t.Fatalf("a key of %d letters is accepted", len(bad))
		}
		if bad != "" && strings.Contains(err.Error(), bad) {
			t.Error("the error shows the key")
		}
	}
	links := testLinks(t, testKey)
	raw, _ := hex.DecodeString(testKey)
	for _, format := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
		for _, value := range []any{links, *links} {
			if text := fmt.Sprintf(format, value); strings.Contains(text, testKey[:16]) || strings.Contains(text, fmt.Sprint(raw[0], " ", raw[1])) {
				t.Errorf("%s prints the key", format)
			}
		}
	}
}
