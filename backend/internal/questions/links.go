// Package questions is «اسأل الشيخ» (spec 006): a visitor's question, its private
// page, and the answer. The details of who asked stand in one table, and nothing
// here writes them, or a word of a question, into a log or an error.
package questions

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math/big"
	"net/netip"
	"strings"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

const (
	trackLength = 43
	startLength = 32

	// Without what can be read as something else: 0 and O, 1, I and L, U and V.
	codeAlphabet = "23456789ABCDEFGHJKMNPQRSTVWXYZ"
	codeLength   = 5
)

// Links computes the private links of a question and the keys of the day's counts
// (research R2, R4). The database holds only their hashes, so neither it nor a
// backup can open a page.
type Links struct{ key []byte }

func NewLinks(key config.Secret) (*Links, error) {
	decoded, err := hex.DecodeString(key.Expose())
	if err != nil || len(decoded) != sha256.Size {
		return nil, errors.New("questions: the key must be 64 of 0-9 and a-f")
	}
	return &Links{decoded}, nil
}

// String and GoString stand in for the key, which fmt would print.
func (l Links) String() string   { return "questions.Links" }
func (l Links) GoString() string { return l.String() }

// Track is the token of the page «متابعة السؤال».
func (l Links) Track(question uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString(l.sum("track:" + question.String()))
}

// Start is the word in the link of the bot. It does not lead to Track, so what
// Telegram sees does not open the page.
func (l Links) Start(question uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString(l.sum("telegram:" + question.String()))[:startLength]
}

// EmailCount is the key of the day's count of an address that
// identity.NormalizeEmail gave.
func (l Links) EmailCount(normalized string) []byte {
	return l.sum("count:email:" + countedAddress(normalized))
}

// NetworkCount is the key of the day's count of a network.
func (l Links) NetworkCount(address netip.Addr) []byte {
	return l.sum("count:network:" + countedNetwork(address))
}

func (l Links) sum(text string) []byte {
	mac := hmac.New(sha256.New, l.key)
	mac.Write([]byte(text))
	return mac.Sum(nil)
}

// Digest is what the row holds of a link.
func Digest(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// ValidTrack and ValidStart refuse what can be no link before anybody asks the
// database.
func ValidTrack(token string) bool { return validToken(token, trackLength) }
func ValidStart(token string) bool { return validToken(token, startLength) }

func validToken(token string, length int) bool {
	return len(token) == length && !strings.ContainsFunc(token, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' && r != '_'
	})
}

// newCode is the short number for people who write to us: «Q-7K3M9».
func newCode() (string, error) {
	code := []byte("Q-")
	for range codeLength {
		index, err := rand.Int(rand.Reader, big.NewInt(int64(len(codeAlphabet))))
		if err != nil {
			return "", errors.New("questions: no random number for a code")
		}
		code = append(code, codeAlphabet[index.Int64()])
	}
	return string(code), nil
}

// countedAddress gives the spellings of one mailbox one form: what follows a "+"
// is left out everywhere, and at Gmail the dots, which it does not look at. It is
// for counting only; mail goes to the address as it was typed.
func countedAddress(normalized string) string {
	at := strings.LastIndexByte(normalized, '@')
	if at < 0 {
		return normalized
	}
	name, domain := normalized[:at], normalized[at+1:]
	name, _, _ = strings.Cut(name, "+")
	if domain == "googlemail.com" {
		domain = "gmail.com"
	}
	if domain == "gmail.com" {
		name = strings.ReplaceAll(name, ".", "")
	}
	return name + "@" + domain
}

// countedNetwork is an IPv4 address as it is and the first 64 bits of an IPv6
// address, which is what one connection gets.
func countedNetwork(address netip.Addr) string {
	address = address.Unmap().WithZone("")
	if address.Is4() {
		return address.String()
	}
	return netip.PrefixFrom(address, 64).Masked().String()
}
